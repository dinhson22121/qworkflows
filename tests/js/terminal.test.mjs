import { describe, test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import vm from 'node:vm';
const sessionHelper = createRequire(import.meta.url)('../../internal/platform/web/assets/static/session.js');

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
const TICK_MS = 28;
const MAX_ROW_TYPING_MS = 1500;
const LONG_TEXT = 'x'.repeat(5000);
const MAX_SYNC_PAGES = 20;
const TAIL_URL = '/api/agents/agent-1/messages?tail=500';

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
    get firstChild() {
      return this.children[0] ?? null;
    },
    removeChild(child) {
      this.children = this.children.filter((item) => item !== child);
      child.parent = null;
      return child;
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

function harness(initialHistory) {
  const timers = new Map();
  const counters = { scheduled: 0, elapsedMs: 0 };
  const requests = [];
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
    'agent-history-note': Object.assign(createNode('p'), { hidden: true }),
    'terminal-jump-latest': Object.assign(createNode('button'), { hidden: true }),
  };
  classListOf(elements['agent-status']);
  const state = { history: initialHistory ?? { agent: { epoch: 1 }, messages: [] }, respond: null };
  const document = {
    getElementById: (id) => elements[id] ?? null,
    createElement: createNode,
    createTextNode,
  };
  const sandbox = vm.createContext({
    QWTyping: typing,
    QWSession: sessionHelper,
    document,
    window: { matchMedia: () => ({ matches: false }) },
    fetch: (url) => {
      requests.push(url);
      const body = state.respond ? state.respond(url) : state.history;
      return Promise.resolve({ ok: true, json: () => Promise.resolve(body) });
    },
    EventSource: FakeEventSource,
    Math: Object.assign(Object.create(Math), { random: () => 0 }),
    setTimeout(fn, delay = 0) {
      const id = nextTimerId;
      nextTimerId += 1;
      counters.scheduled += 1;
      counters.elapsedMs += delay;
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
    requests,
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

async function openTerminal(initialHistory) {
  const ui = harness(initialHistory);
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

function rawMessage(seq, text = SHORT_TEXT) {
  return { seq, role: 'assistant', text };
}

describe('terminal history sync', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('loads the latest tail on the initial request', async () => {
    const { ui } = await openTerminal();

    assert.deepEqual(ui.requests, [TAIL_URL]);
  });

  test('keeps at most 2000 rows and drops the oldest first', async () => {
    const messages = Array.from({ length: 2001 }, (_, index) => rawMessage(index + 1));
    const { ui } = await openTerminal({ agent: { epoch: 1 }, messages });
    await flush();

    const rows = ui.elements.terminal.children;
    assert.equal(rows.length, 2000);
  });

  test('reconnect pages forward from the last seen seq while more messages remain', async () => {
    const { ui, source } = await openTerminal({
      agent: { epoch: 1 },
      messages: [rawMessage(1), rawMessage(2)],
    });
    ui.state.respond = (url) => ({
      'after=2': { agent: { epoch: 1 }, messages: [rawMessage(3), rawMessage(4)], hasMore: true, nextAfter: 4 },
      'after=4': { agent: { epoch: 1 }, messages: [rawMessage(5)], hasMore: false, nextAfter: 5 },
    })[url.split('?')[1]];

    source.dispatch('error');
    source.dispatch('open');
    await flush();

    const pages = ui.requests.filter((url) => url.includes('?'));
    assert.deepEqual(pages, [TAIL_URL, '/api/agents/agent-1/messages?after=2', '/api/agents/agent-1/messages?after=4']);
    assert.equal(ui.elements.terminal.children.length, 5);
  });

  test('stops paging after the bounded number of sync pages', async () => {
    const { ui, source } = await openTerminal();
    ui.state.respond = () => ({ agent: { epoch: 1 }, messages: [], hasMore: true, nextAfter: 0 });

    source.dispatch('open');
    await flush();

    assert.equal(ui.requests.length, 1 + MAX_SYNC_PAGES);
  });
});

describe('terminal typing cap', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('finishes a very long row within the typing time cap', async () => {
    const { ui, source } = await openTerminal();

    source.dispatch('message', assistantMessage(1, LONG_TEXT));
    ui.runTimers();

    assert.ok(ui.counters.elapsedMs <= MAX_ROW_TYPING_MS + TICK_MS, `elapsed ${ui.counters.elapsedMs}`);
    assert.equal(textOf(ui.elements.terminal.children[0]).includes(LONG_TEXT), true);
  });

  test('flushes queued rows instantly when a capped row blocks the queue', async () => {
    const { ui, source } = await openTerminal();
    source.dispatch('message', assistantMessage(1, LONG_TEXT));
    for (let seq = 2; seq <= 4; seq += 1) {
      source.dispatch('message', assistantMessage(seq));
    }

    ui.runTimers();

    assert.ok(ui.counters.elapsedMs <= MAX_ROW_TYPING_MS + TICK_MS, `elapsed ${ui.counters.elapsedMs}`);
    const rows = ui.elements.terminal.children;
    assert.equal(rows.length, 4);
    assert.equal(textOf(rows[0]).includes(LONG_TEXT), true);
    assert.ok(rows.slice(1).every((row) => textOf(row).includes(SHORT_TEXT)));
  });

  test('animates the next row normally once a capped row had nothing waiting', async () => {
    const { ui, source } = await openTerminal();
    source.dispatch('message', assistantMessage(1, LONG_TEXT));
    ui.runTimers();
    const elapsedAfterCap = ui.counters.elapsedMs;

    source.dispatch('message', assistantMessage(2));
    ui.runTimers();

    assert.equal(ui.counters.elapsedMs - elapsedAfterCap, TICKS_PER_SHORT_ROW * TICK_MS);
  });
});


describe('terminal epoch and ordering on history sync', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('resets and reloads the tail when a catch-up response carries a different epoch', async () => {
    const { ui, source } = await openTerminal({ agent: { epoch: 1 }, messages: [rawMessage(1, 'old epoch row')] });
    ui.state.respond = (url) => (url.includes('tail=')
      ? { agent: { epoch: 2 }, messages: [rawMessage(1, 'new epoch row')], hasMore: false }
      : { agent: { epoch: 2 }, messages: [rawMessage(9, 'stray row')], hasMore: false });

    source.dispatch('open');
    await flush();

    const rows = ui.elements.terminal.children;
    assert.equal(rows.length, 1);
    assert.equal(textOf(rows[0]).includes('new epoch row'), true);
    assert.equal(ui.requests.at(-1), TAIL_URL);
  });

  test('catch-up rows wait behind rows that are still queued', async () => {
    const { ui, source } = await openTerminal();
    source.dispatch('message', assistantMessage(1, 'first queued row'));
    source.dispatch('message', assistantMessage(2, 'second queued row'));
    ui.state.respond = () => ({ agent: { epoch: 1 }, messages: [rawMessage(3, 'catch up row')], hasMore: false });

    source.dispatch('open');
    await flush();
    ui.runTimers();

    const order = ui.elements.terminal.children.map((row) => textOf(row));
    assert.equal(order.length, 3);
    assert.equal(order[0].includes('first queued row'), true);
    assert.equal(order[1].includes('second queued row'), true);
    assert.equal(order[2].includes('catch up row'), true);
  });
});

describe('terminal history note', () => {
  test('is shown for an unreadable history and hidden once messages load again', async () => {
    const ui = harness({ agent: { epoch: 1 }, messages: [], historyUnavailable: true });
    const note = ui.elements['agent-history-note'];
    await flush();
    assert.equal(note.hidden, false);

    ui.state.history = { agent: { epoch: 1 }, messages: [], historyUnavailable: false };
    FakeEventSource.instances.at(-1).dispatch('open');
    await flush();
    assert.equal(note.hidden, false);

    ui.state.history = { agent: { epoch: 1 }, messages: [{ seq: 1, role: 'user', text: 'hi' }], historyUnavailable: false };
    FakeEventSource.instances.at(-1).dispatch('open');
    await flush();
    assert.equal(note.hidden, true);
  });
});

describe('terminal shared stream slim message and re-fetch', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('re-fetches an older seq and updates the existing tool row in place', async () => {
    const { ui, source } = await openTerminal({
      agent: { epoch: 1 },
      messages: [
        { seq: 1, role: 'tool', toolName: 'Bash', text: 'ls', hasResult: false },
        { seq: 2, role: 'assistant', text: 'working' },
      ],
    });
    assert.equal(textOf(ui.elements.terminal.children[0]).includes('running'), true);

    ui.state.respond = (url) => {
      if (url.endsWith('after=0')) {
        return {
          agent: { epoch: 1 },
          messages: [
            { seq: 1, role: 'tool', toolName: 'Bash', text: 'ls', hasResult: true, result: 'ok.txt' },
            { seq: 2, role: 'assistant', text: 'working' },
          ],
          hasMore: false,
        };
      }
      return { agent: { epoch: 1 }, messages: [], hasMore: false };
    };

    source.dispatch('message', { agentId: AGENT_ID, seq: 1 });
    await flush();

    assert.equal(ui.requests.at(-1), '/api/agents/agent-1/messages?after=0');
    assert.equal(ui.elements.terminal.children.length, 2);
    assert.equal(textOf(ui.elements.terminal.children[0]).includes('ok.txt'), true);
  });

  test('batches slim message fetches so only one request is in flight at a time', async () => {
    const { ui, source } = await openTerminal({
      agent: { epoch: 1 },
      messages: [rawMessage(1)],
    });
    let inFlight = 0;
    let maxInFlight = 0;
    const resolvers = [];
    ui.state.respond = (url) => {
      inFlight += 1;
      maxInFlight = Math.max(maxInFlight, inFlight);
      return new Promise((resolve) => {
        resolvers.push(() => {
          inFlight -= 1;
          resolve({
            agent: { epoch: 1 },
            messages: url.includes('after=1') ? [rawMessage(2), rawMessage(3)] : [rawMessage(4)],
            hasMore: false,
          });
        });
      });
    };

    source.dispatch('message', { agentId: AGENT_ID, seq: 2 });
    source.dispatch('message', { agentId: AGENT_ID, seq: 3 });
    source.dispatch('message', { agentId: AGENT_ID, seq: 4 });
    await flush();

    assert.equal(maxInFlight, 1);
    assert.equal(resolvers.length, 1);

    resolvers[0]();
    await flush();
    assert.equal(maxInFlight, 1);
    assert.equal(resolvers.length, 2);

    resolvers[1]();
    await flush();
    assert.equal(ui.elements.terminal.children.length, 4);
  });
});

function classListOf(node, initial = '') {
  const names = new Set(initial.split(' ').filter(Boolean));
  node.classList = {
    toggle(name, force) {
      const on = force ?? !names.has(name);
      if (on) {
        names.add(name);
      } else {
        names.delete(name);
      }
      return on;
    },
    contains: (name) => names.has(name),
  };
  return node.classList;
}

describe('terminal agent change on a page without a status chip', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('resets and reloads the tail on an epoch change', async () => {
    const { ui, source } = await openTerminal({ agent: { epoch: 1 }, messages: [rawMessage(1, 'old epoch row')] });
    delete ui.elements['agent-status'];
    ui.state.history = { agent: { epoch: 2 }, messages: [rawMessage(1, 'new epoch row')] };

    source.dispatch('agent_changed', { agentId: AGENT_ID, epoch: 2, status: 'running' });
    await flush();

    const rows = ui.elements.terminal.children;
    assert.equal(rows.length, 1);
    assert.equal(textOf(rows[0]).includes('new epoch row'), true);
    assert.equal(ui.requests.at(-1), TAIL_URL);
  });
});

describe('terminal agent status chip', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  test('clears is-running when the agent finishes', async () => {
    const { ui, source } = await openTerminal();
    const status = ui.elements['agent-status'];
    const classes = classListOf(status, 'agent-chip is-running');

    source.dispatch('agent_changed', { agentId: AGENT_ID, epoch: 1, status: 'finished' });

    assert.equal(classes.contains('is-running'), false);
    assert.equal(status.textContent, 'Finished');
  });

  test('sets is-running when the agent runs again', async () => {
    const { ui, source } = await openTerminal();
    const status = ui.elements['agent-status'];
    const classes = classListOf(status, 'agent-chip');

    source.dispatch('agent_changed', { agentId: AGENT_ID, epoch: 1, status: 'running' });

    assert.equal(classes.contains('is-running'), true);
    assert.equal(status.textContent, 'Running');
  });
});

describe('terminal reader position', () => {
  beforeEach(() => {
    FakeEventSource.instances = [];
  });

  function setScroll(terminal, scrollTop) {
    terminal.scrollHeight = 1000;
    terminal.clientHeight = 200;
    terminal.scrollTop = scrollTop;
  }

  function respondWithNewRow(ui) {
    ui.state.respond = (url) => (url.includes('after=')
      ? { agent: { epoch: 1 }, messages: [rawMessage(2, 'new row')], hasMore: false }
      : ui.state.history);
  }

  test('keeps the position and offers a jump button when new rows arrive above the end', async () => {
    const { ui, source } = await openTerminal({ agent: { epoch: 1 }, messages: [rawMessage(1)] });
    const terminal = ui.elements.terminal;
    setScroll(terminal, 0);
    respondWithNewRow(ui);

    source.dispatch('open');
    await flush();

    assert.equal(terminal.children.length, 2);
    assert.equal(terminal.scrollTop, 0);
    assert.equal(ui.elements['terminal-jump-latest'].hidden, false);
  });

  test('follows the end when new rows arrive while the reader is at the end', async () => {
    const { ui, source } = await openTerminal({ agent: { epoch: 1 }, messages: [rawMessage(1)] });
    const terminal = ui.elements.terminal;
    setScroll(terminal, 800);
    respondWithNewRow(ui);

    source.dispatch('open');
    await flush();

    assert.equal(terminal.scrollTop, 1000);
    assert.equal(ui.elements['terminal-jump-latest'].hidden, true);
  });

  test('the jump button scrolls to the end and hides', async () => {
    const { ui, source } = await openTerminal({ agent: { epoch: 1 }, messages: [rawMessage(1)] });
    const terminal = ui.elements.terminal;
    const jump = ui.elements['terminal-jump-latest'];
    setScroll(terminal, 0);
    respondWithNewRow(ui);
    source.dispatch('open');
    await flush();

    jump.listeners.click.forEach((listener) => listener({}));

    assert.equal(terminal.scrollTop, 1000);
    assert.equal(jump.hidden, true);
  });

  test('the jump button hides once the reader scrolls back to the end', async () => {
    const { ui, source } = await openTerminal({ agent: { epoch: 1 }, messages: [rawMessage(1)] });
    const terminal = ui.elements.terminal;
    const jump = ui.elements['terminal-jump-latest'];
    setScroll(terminal, 0);
    respondWithNewRow(ui);
    source.dispatch('open');
    await flush();

    setScroll(terminal, 800);
    terminal.listeners.scroll.forEach((listener) => listener({}));

    assert.equal(jump.hidden, true);
  });
});
