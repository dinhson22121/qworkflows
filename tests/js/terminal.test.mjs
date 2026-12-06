import { describe, test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import vm from 'node:vm';

const require = createRequire(import.meta.url);
const typing = require('../../internal/platform/web/assets/static/typing.js');
const terminalSource = readFileSync(
  new URL('../../internal/platform/web/assets/static/terminal.js', import.meta.url),
  'utf8',
);

const AGENT_ID = 'agent-1';
const SHORT_TEXT = 'abcdefghij';
const BACKLOG_OVER_LIMIT = 42;
const TICKS_PER_SHORT_ROW = 5;

function createNode(tag) {
  return {
    tag,
    children: [],
    parent: null,
    className: '',
    textContent: '',
    hidden: false,
    dataset: {},
    scrollHeight: 0,
    scrollTop: 0,
    clientHeight: 0,
    listeners: {},
    appendChild(child) {
      child.parent = this;
      this.children.push(child);
      return child;
    },
    append(...nodes) {
      for (const node of nodes) {
        this.appendChild(typeof node === 'string' ? createTextNode(node) : node);
      }
    },
    remove() {
      if (this.parent) {
        this.parent.children = this.parent.children.filter((child) => child !== this);
        this.parent = null;
      }
    },
    replaceChildren() {
      this.children = [];
    },
    setAttribute(name, value) {
      this[name] = String(value);
    },
    getAttribute(name) {
      return this[name] ?? null;
    },
    addEventListener(type, listener) {
      (this.listeners[type] ??= []).push(listener);
    },
  };
}

function createTextNode(data) {
  return { data, children: [], remove() {} };
}

function textOf(node) {
  if (node.data !== undefined) {
    return node.data;
  }
  return node.children.map(textOf).join('') + (node.textContent ?? '');
}

class FakeEventSource {
  static instances = [];

  constructor(url) {
    this.url = url;
    this.listeners = {};
    FakeEventSource.instances.push(this);
  }

  addEventListener(type, listener) {
    (this.listeners[type] ??= []).push(listener);
  }

  dispatch(type, payload) {
    for (const listener of this.listeners[type] ?? []) {
      listener({ data: payload === undefined ? '' : JSON.stringify(payload) });
    }
  }
}

function harness() {
  const timers = new Map();
  const counters = { scheduled: 0 };
  let nextTimerId = 1;
  const elements = {
    terminal: Object.assign(createNode('section'), {
      dataset: {
        messagesUrl: '/api/agents/agent-1/messages',
        streamUrl: '/api/events?agent=agent-1',
        agentId: AGENT_ID,
        labelLines: '%d lines',
        labelRunning: 'running',
        labelResultError: 'error',
        labelReconnecting: 'reconnecting',
      },
    }),
    'agent-status': Object.assign(createNode('span'), {
      dataset: { labelRunning: 'Running', labelFinished: 'Finished' },
    }),
    'agent-connection': Object.assign(createNode('span'), { hidden: true }),
  };
  const state = { history: { agent: { epoch: 1 }, messages: [] } };
  const document = {
    getElementById: (id) => elements[id] ?? null,
    createElement: createNode,
    createTextNode,
  };
  const sandbox = vm.createContext({
    QWTyping: typing,
    document,
    window: { matchMedia: () => ({ matches: false }) },
    fetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve(state.history) }),
    EventSource: FakeEventSource,
    Math: Object.assign(Object.create(Math), { random: () => 0 }),
    setTimeout(fn) {
      const id = nextTimerId;
      nextTimerId += 1;
      counters.scheduled += 1;
      timers.set(id, fn);
      return id;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
    console,
  });
  vm.runInContext(terminalSource, sandbox);
  return {
    elements,
    state,
    counters,
    pendingTimers: () => timers.size,
    runTimers() {
      while (timers.size > 0) {
        const [id, fn] = timers.entries().next().value;
        timers.delete(id);
        fn();
      }
    },
  };
}

const flush = () => new Promise((resolve) => setImmediate(resolve));

function assistantMessage(seq, text = SHORT_TEXT) {
  return { agentId: AGENT_ID, message: { seq, role: 'assistant', text } };
}

async function openTerminal() {
  const ui = harness();
  await flush();
  const source = FakeEventSource.instances.at(-1);
  return { ui, source };
}

describe('terminal connection state', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('shows the reconnecting label when the stream errors', async () => {
    const { ui, source } = await openTerminal();
    const chip = ui.elements['agent-connection'];

    source.dispatch('error');

    assert.equal(chip.hidden, false);
    assert.equal(chip.textContent, 'reconnecting');
  });

  test('clears the reconnecting label when the stream reopens', async () => {
    const { ui, source } = await openTerminal();
    const chip = ui.elements['agent-connection'];
    source.dispatch('error');

    source.dispatch('open');

    assert.equal(chip.hidden, true);
    assert.equal(chip.textContent, '');
  });
});

describe('terminal epoch reset', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('cancels the in-flight typing timer when the epoch changes', async () => {
    const { ui, source } = await openTerminal();
    source.dispatch('message', assistantMessage(1, 'stale transcript text'));
    assert.equal(ui.pendingTimers(), 1);
    ui.state.history = { agent: { epoch: 2 }, messages: [] };

    source.dispatch('agent_changed', { agentId: AGENT_ID, epoch: 2, status: 'running' });

    assert.equal(ui.pendingTimers(), 0);
  });
});

describe('terminal typing backlog', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('animates each row while the backlog stays within the limit', async () => {
    const { ui, source } = await openTerminal();
    source.dispatch('message', assistantMessage(1));
    source.dispatch('message', assistantMessage(2));

    ui.runTimers();

    assert.equal(ui.counters.scheduled, 2 * TICKS_PER_SHORT_ROW);
  });

  test('flushes queued rows instantly once the backlog exceeds the limit', async () => {
    const { ui, source } = await openTerminal();
    for (let seq = 1; seq <= BACKLOG_OVER_LIMIT; seq += 1) {
      source.dispatch('message', assistantMessage(seq));
    }

    ui.runTimers();

    assert.equal(ui.counters.scheduled, TICKS_PER_SHORT_ROW);
    const rows = ui.elements.terminal.children;
    assert.equal(rows.length, BACKLOG_OVER_LIMIT);
    assert.ok(rows.every((row) => textOf(row).includes(SHORT_TEXT)));
  });
});
