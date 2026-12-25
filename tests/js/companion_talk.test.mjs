import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const talk = require('../../internal/platform/web/assets/static/companion_talk.js');

const flush = async () => { for (let i = 0; i < 6; i += 1) await new Promise((resolve) => setImmediate(resolve)); };
const labels = { 'ws.talk.name': 'Haiku-chan', 'ws.talk.hint': 'she only suggests', 'ws.talk.placeholder': 'ask', 'ws.talk.input': 'to her', 'ws.talk.thinking': 'thinking', 'ws.talk.tokens': 'Tokens', 'ws.talk.use': 'Use', 'ws.talk.replace': 'Replace?', 'ws.talk.copy': 'Copy', 'ws.talk.copied': 'Copied', 'ws.talk.unknown_lead': 'Unknown lead', 'ws.talk.you': 'You', 'ws.talk.notice': 'Notice' };

function element(extra = {}) {
  const listeners = {};
  const classes = new Set();
  return {
    hidden: false, textContent: '', children: [], dataset: {}, attrs: {}, scrollTop: 0, scrollHeight: 0,
    classList: { toggle: (name, on) => (on ? classes.add(name) : classes.delete(name)), contains: (name) => classes.has(name) },
    addEventListener: (type, fn) => { listeners[type] = fn; },
    setAttribute(name, value) { this.attrs[name] = value; },
    replaceChildren(...nodes) { this.children = nodes; },
    append(...nodes) { this.children.push(...nodes); },
    contains: () => false,
    fire: (type, event = {}) => listeners[type]?.(event),
    ...extra,
  };
}

const state = (extra = {}) => ({ on: true, tokens_used: 1200, tokens_limit: 200000, busy: false, lines: [], ...extra });
const at = (ms) => new Date(ms).toISOString();

function setup(t, { states = [state()], reply, store = new Map(), hidden = false, reduced = true, writing = false, unsent = '', known = { a1: 'alpha · opus' } } = {}) {
  const calls = [];
  const timers = new Map();
  let nextTimer = 0;
  const events = [];
  const copied = [];
  const filled = [];
  const names = ['bubble', 'question', 'answer', 'quiet', 'announce', 'toggle', 'list', 'draft', 'draft-name', 'draft-text', 'draft-use', 'draft-dismiss', 'tokens', 'limit', 'stage'];
  const nodes = Object.fromEntries(names.map((name) => [name, element({ hidden: true })]));
  const card = element({ querySelector: (selector) => nodes[selector.slice('[data-talk-'.length, -1)], dispatchEvent: (event) => events.push([event.type, event.detail]) });
  const receivers = [];
  const box = {
    setCompanion: (receiver) => receivers.push(receiver),
    isWritingTo: () => writing,
    unsentText: () => unsent,
    leadName: (id) => known[id] ?? '',
    fill: (draft) => filled.push(draft),
    onLeads: () => {},
  };
  const doc = element({ hidden, createElement: () => element(), documentElement: { lang: 'en' } });
  const queue = [...states];
  const env = {
    document: doc,
    now: () => 1_000_000,
    reducedMotion: () => reduced,
    setTimeout: (fn, ms) => { nextTimer += 1; timers.set(nextTimer, { fn, ms }); return nextTimer; },
    clearTimeout: (id) => timers.delete(id),
    localStorage: { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) },
    navigator: { clipboard: { writeText: async (text) => copied.push(text) } },
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init?.detail; } },
    location: { assign: (url) => events.push(['assign', url]) },
    fetch: async (url, init) => {
      calls.push({ url, method: init.method ?? 'GET', body: init.body });
      const answer = init.method === 'POST' ? await reply : { status: 200, body: queue.length > 1 ? queue.shift() : queue[0] };
      return { ok: answer.status < 400, status: answer.status, json: async () => answer.body };
    },
  };
  const api = talk.bind(env, box, card, labels);
  const run = (ms) => {
    for (const [id, timer] of [...timers]) {
      if (timer.ms !== ms) continue;
      timers.delete(id);
      timer.fn();
    }
  };
  return { api, nodes, calls, receivers, events, copied, filled, store, doc, run, timers, her: () => receivers.at(-1) };
}

describe('asking for the state', () => {
  test('asks only while the page is visible, about every half minute', async (t) => {
    const h = setup(t, { hidden: true });
    await flush();
    h.run(30000);
    await flush();
    assert.equal(h.calls.length, 0);
    h.doc.hidden = false;
    h.doc.fire('visibilitychange');
    await flush();
    assert.deepEqual(h.calls.map((call) => call.url), ['/api/companion?watch=1']);
    h.run(30000);
    await flush();
    assert.equal(h.calls.length, 2);
  });

  test('shows nothing when the agent is off', async (t) => {
    const h = setup(t, { states: [{ on: false, lines: [] }] });
    await flush();
    assert.equal(h.her(), null);
    for (const name of ['bubble', 'toggle', 'list', 'draft', 'tokens', 'limit']) assert.equal(h.nodes[name].hidden, true, name);
  });

  test('shows the tokens used today, and one sentence at the limit', async (t) => {
    const h = setup(t, { states: [state(), state({ tokens_used: 200000 })] });
    await flush();
    assert.equal(h.nodes.tokens.textContent, 'Tokens 1,200 / 200,000');
    assert.equal(h.nodes.limit.hidden, true);
    h.run(30000);
    await flush();
    assert.equal(h.nodes.limit.hidden, false);
  });
});

describe('talking to her', () => {
  const answer = (extra = {}) => ({ status: 200, body: { text: 'Two agents.', gesture: 'nod', mood: 'happy', ...extra } });

  test('thinks, then answers in the bubble under the question, once announced', async (t) => {
    let release;
    const h = setup(t, { reply: new Promise((resolve) => { release = resolve; }) });
    await flush();
    const done = h.her().send('how many?');
    await flush();
    assert.deepEqual([h.nodes.bubble.hidden, h.nodes.question.hidden, h.nodes.question.textContent, h.nodes.quiet.hidden, h.her().blocked], [false, true, '', false, 'companion_busy']);
    assert.deepEqual(h.events.at(-1), ['qw:companion-gesture', { gesture: 'think', mood: 'focused' }]);
    release(answer());
    await done;
    assert.deepEqual([h.nodes.answer.textContent, h.nodes.announce.textContent, h.nodes.quiet.hidden, h.her().blocked], ['Two agents.', 'Two agents.', true, '']);
    assert.ok(h.events.some(([type, detail]) => type === 'qw:companion-gesture' && detail.gesture === 'nod'));
    assert.equal(h.nodes.stage.classList.contains('is-talking'), true);
    assert.equal(h.calls.find((call) => call.method === 'POST').body, JSON.stringify({ message: 'how many?' }));
  });

  test('types the answer out unless motion is reduced', async (t) => {
    const h = setup(t, { reply: answer(), reduced: false });
    await flush();
    await h.her().send('how many?');
    assert.ok(h.nodes.answer.textContent.length < 'Two agents.'.length);
    for (let i = 0; i < 20; i += 1) h.run(30);
    assert.equal(h.nodes.answer.textContent, 'Two agents.');
  });

  for (const [name, text, ms] of [['a short answer at least six seconds', 'Two agents.', 6000], ['a long answer sixty ms a character', 'x'.repeat(280), 16800]]) {
    test(`keeps ${name}, longer while pointed at`, async (t) => {
      const h = setup(t, { reply: answer({ text }) });
      await flush();
      await h.her().send('?');
      h.nodes.bubble.fire('mouseenter');
      h.run(ms);
      assert.equal(h.nodes.bubble.hidden, false);
      h.nodes.bubble.fire('mouseleave');
      assert.equal(h.nodes.bubble.hidden, true);
      assert.equal(h.nodes.stage.classList.contains('is-talking'), false);
    });
  }

  for (const [status, code] of [[409, 'companion_busy'], [404, 'companion_off'], [413, 'companion_text_too_long']]) {
    test(`reports ${code} and takes the bubble away`, async (t) => {
      const h = setup(t, { reply: { status, body: { error: code.replace('companion_text', 'text') } } });
      await flush();
      await assert.rejects(h.her().send('?'), { code });
      assert.equal(h.nodes.bubble.hidden, true);
    });
  }

  test('goes to the sign-in page when signed out', async (t) => {
    const h = setup(t, { reply: { status: 401, body: {} } });
    await flush();
    await assert.rejects(h.her().send('?'), { code: 'signed_out' });
    assert.ok(h.events.some(([type, url]) => type === 'assign' && url === '/login'));
  });
});

describe('after a turn', () => {
  const draft = { lead_id: 'a1', text: 'run the tests' };

  test('shows a draft again when she writes it again', async (t) => {
    const store = new Map([['qw_companion_dismissed', 'a1\nrun the tests']]);
    const h = setup(t, { store, reply: { status: 200, body: { text: 'Here.', draft } } });
    await flush();
    await h.her().send('draft it');
    assert.equal(h.nodes.draft.hidden, false);
  });

  test('closes the next answer on time after a failed turn under the pointer', async (t) => {
    let answer = { status: 409, body: { error: 'companion_busy' } };
    const h = setup(t, { reply: { get status() { return answer.status; }, get body() { return answer.body; } } });
    await flush();
    const first = h.her().send('?');
    h.nodes.bubble.fire('mouseenter');
    await assert.rejects(first);
    answer = { status: 200, body: { text: 'Two agents.' } };
    await h.her().send('?');
    h.run(6000);
    assert.equal(h.nodes.bubble.hidden, true);
  });

  test('announces the same answer again for a new question', async (t) => {
    const h = setup(t, { reply: { status: 200, body: { text: 'Two agents.' } } });
    await flush();
    await h.her().send('?');
    const second = h.her().send('?');
    assert.equal(h.nodes.announce.textContent, '');
    await second;
  });

  test('asks for the state at once when she turns out to be off', async (t) => {
    const h = setup(t, { states: [state(), { on: false }], reply: { status: 404, body: { error: 'companion_off' } } });
    await flush();
    await assert.rejects(h.her().send('?'));
    await flush();
    assert.equal(h.her(), null);
  });

  test('says that a draft was copied', async (t) => {
    const h = setup(t, { states: [state({ lines: [{ role: 'companion', text: 'x', at: at(1), draft }] })], known: {} });
    await flush();
    h.nodes['draft-use'].fire('click');
    await flush();
    assert.equal(h.nodes['draft-use'].textContent, 'Copied');
  });
});

describe('notices', () => {
  const notice = (ms, text = 'A lead waits.') => state({ lines: [{ role: 'notice', text, gesture: 'wave', mood: 'idle', at: at(ms) }] });

  test('use the bubble once, also with several tabs', async (t) => {
    const store = new Map();
    const first = setup(t, { states: [notice(990_000)], store });
    await flush();
    const second = setup(t, { states: [notice(990_000)], store });
    await flush();
    assert.equal(first.nodes.answer.textContent, 'A lead waits.');
    assert.equal(second.nodes.bubble.hidden, true);
  });

  test('do not pop up when old', async (t) => {
    const h = setup(t, { states: [notice(100_000)] });
    await flush();
    assert.equal(h.nodes.bubble.hidden, true);
  });

  test('wait while the owner reads an answer or writes to her', async (t) => {
    const busy = setup(t, { states: [notice(990_000)], writing: true });
    await flush();
    assert.equal(busy.nodes.bubble.hidden, true);
    const h = setup(t, { states: [state(), notice(990_000)], reply: { status: 200, body: { text: 'Two agents.' } } });
    await flush();
    await h.her().send('?');
    await flush();
    assert.equal(h.nodes.answer.textContent, 'Two agents.');
    h.run(6000);
    assert.equal(h.nodes.answer.textContent, 'A lead waits.');
  });
});

describe('conversation and drafts', () => {
  const lines = [
    { role: 'owner', text: '<b>hi</b>', at: at(1) },
    { role: 'companion', text: 'Here is a draft.', at: at(2), draft: { lead_id: 'a1', text: 'run the tests' } },
  ];

  test('lists the last lines as text, closed until opened', async (t) => {
    const h = setup(t, { states: [state({ lines })] });
    await flush();
    assert.deepEqual([h.nodes.toggle.hidden, h.nodes.list.hidden], [false, true]);
    h.nodes.toggle.fire('click');
    assert.equal(h.nodes.list.hidden, false);
    assert.equal(h.nodes.toggle.attrs['aria-expanded'], 'true');
    assert.deepEqual(h.nodes.list.children.map((item) => item.children.map((part) => part.textContent)), [['You', '<b>hi</b>'], ['Haiku-chan', 'Here is a draft.']]);
  });

  test('a draft fills the box for its lead and is never sent', async (t) => {
    const h = setup(t, { states: [state({ lines })] });
    await flush();
    assert.deepEqual([h.nodes.draft.hidden, h.nodes['draft-name'].textContent, h.nodes['draft-text'].textContent], [false, 'alpha · opus', 'run the tests']);
    h.nodes['draft-use'].fire('click');
    assert.deepEqual(h.filled, [{ receiver: 'lead:a1', text: 'run the tests' }]);
    assert.equal(h.nodes.draft.hidden, true);
    assert.equal(h.calls.some((call) => call.method === 'POST'), false);
  });

  test('asks before it replaces an unsent text', async (t) => {
    const h = setup(t, { states: [state({ lines })], unsent: 'mine' });
    await flush();
    h.nodes['draft-use'].fire('click');
    assert.deepEqual([h.filled.length, h.nodes['draft-use'].textContent], [0, 'Replace?']);
    h.nodes['draft-use'].fire('click');
    assert.equal(h.filled.length, 1);
  });

  test('a draft for a lead nobody knows can only be copied', async (t) => {
    const h = setup(t, { states: [state({ lines })], known: {} });
    await flush();
    assert.deepEqual([h.nodes['draft-name'].textContent, h.nodes['draft-use'].textContent], ['Unknown lead', 'Copy']);
    h.nodes['draft-use'].fire('click');
    assert.deepEqual([h.copied, h.filled], [['run the tests'], []]);
  });

  test('a dismissed draft stays away', async (t) => {
    const store = new Map();
    const h = setup(t, { states: [state({ lines })], store });
    await flush();
    h.nodes['draft-dismiss'].fire('click');
    const again = setup(t, { states: [state({ lines })], store });
    await flush();
    assert.deepEqual([h.nodes.draft.hidden, again.nodes.draft.hidden], [true, true]);
  });
});

describe('the question in the bubble', () => {
  test('is the one the server kept, never the typed one', async (t) => {
    const h = setup(t, { reply: { status: 200, body: { question: 'check [REDACTED]', text: 'No.', gesture: 'nod', mood: 'happy' } } });
    await flush();
    await h.her().send('check typed-value');
    assert.deepEqual([h.nodes.question.hidden, h.nodes.question.textContent], [false, 'check [REDACTED]']);
  });
});
