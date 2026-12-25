import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const message = require('../../internal/platform/web/assets/static/lead_message.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));
const lead = (id, state = 'idle', extra = {}) => ({ id, state, title: '', project: `p-${id}`, model: 'opus', startedAt: `2026-12-25T0${id.length}:00:00Z`, ...extra });
const labels = Object.fromEntries(['network', 'generic', 'lead_busy', 'lead_not_ready', 'session_stopped', 'not_found', 'text_too_long', 'unauthorized']
  .map((code) => [`chat.error.${code}`, code]));
Object.assign(labels, { 'ws.message.waiting': 'waiting', 'ws.message.sent': 'sent', 'ws.message.kept': 'kept' });

function element(extra = {}) {
  const listeners = {};
  return {
    hidden: false, disabled: false, readOnly: false, textContent: '', value: '', href: '', style: {}, scrollHeight: 22, children: [],
    addEventListener: (type, fn) => { listeners[type] = [...(listeners[type] ?? []), fn]; },
    replaceChildren(...nodes) { this.children = nodes; },
    fire: (type, event = {}) => listeners[type]?.forEach((fn) => fn(event)),
    ...extra,
  };
}

function setup(t, { stored = {}, reply = { status: 200 }, leads, projects = 1 } = {}) {
  const previous = globalThis.fetch;
  t.after(() => { globalThis.fetch = previous; });
  const sent = [];
  const events = [];
  globalThis.fetch = async (url, init) => {
    sent.push({ url, body: init.body });
    if (reply.fails) throw new Error('offline');
    return { ok: reply.status < 400, status: reply.status, text: async () => '', json: async () => ({ error: reply.code }), headers: { get: () => '' } };
  };
  const names = ['form', 'name', 'select', 'input', 'send', 'status', 'chat', 'empty', 'noprojects'];
  const nodes = Object.fromEntries(names.map((name) => [name, element()]));
  const box = element({ dataset: { labels: JSON.stringify(labels) }, querySelector: (selector) => nodes[selector.slice('[data-message-'.length, -1)], dispatchEvent: (event) => events.push(event.type) });
  const store = new Map(Object.entries(stored));
  const doc = { documentElement: { lang: 'en' }, createElement: () => element(), getElementById: () => null, addEventListener() {} };
  const env = { document: doc, sessionStorage: { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) }, CustomEvent: class { constructor(type) { this.type = type; } } };
  const api = message.bindBox(env, box);
  if (leads) api.setLeads(leads, projects);
  const type = (text) => { nodes.input.value = text; nodes.input.fire('input'); };
  const send = async () => { nodes.send.fire('click'); await flush(); await flush(); };
  return { api, nodes, sent, events, store, type, send };
}

describe('message box receivers', () => {
  test('names the only lead and leaves stopped ones out', (t) => {
    const h = setup(t, { leads: [lead('a'), lead('bb', 'stopped')] });
    assert.equal(h.nodes.form.hidden, false);
    assert.equal(h.nodes.name.textContent, 'p-a · opus');
    assert.equal(h.nodes.select.hidden, true);
  });

  test('offers a choice between several leads and keeps it for the tab', (t) => {
    const h = setup(t, { stored: { qw_message_receiver: 'lead:bb' }, leads: [lead('a'), lead('bb')] });
    assert.equal(h.nodes.select.hidden, false);
    assert.equal(h.nodes.select.children.length, 2);
    assert.equal(h.nodes.select.value, 'lead:bb');
    h.nodes.select.value = 'lead:a';
    h.nodes.select.fire('change');
    assert.equal(h.store.get('qw_message_receiver'), 'lead:a');
  });

  test('offers to start a lead when there is none, or says why it cannot', (t) => {
    const none = setup(t, { leads: [] });
    assert.deepEqual([none.nodes.form.hidden, none.nodes.empty.hidden, none.nodes.noprojects.hidden], [true, false, true]);
    const closed = setup(t, { leads: [], projects: 0 });
    assert.deepEqual([closed.nodes.form.hidden, closed.nodes.empty.hidden, closed.nodes.noprojects.hidden], [true, true, false]);
  });

  test('never moves an unsent message to another lead on its own', async (t) => {
    const h = setup(t, { leads: [lead('a'), lead('bb')] });
    h.nodes.select.value = 'lead:a';
    h.nodes.select.fire('change');
    h.type('ship it');
    h.api.setLeads([lead('bb')], 1);
    assert.equal(h.nodes.select.value, 'lead:a');
    assert.equal(h.nodes.status.textContent, 'not_found');
    await h.send();
    assert.equal(h.sent.length, 0);
    assert.equal(h.nodes.input.value, 'ship it');
  });
});

describe('message box sending', () => {
  test('sends through the lead endpoint, empties the box, links to Chat and lets her react', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.type('ship it');
    await h.send();
    assert.deepEqual(h.sent, [{ url: '/api/leads/a/messages', body: JSON.stringify({ text: 'ship it' }) }]);
    assert.equal(h.nodes.input.value, '');
    assert.equal(h.store.get('qw_message_draft'), '');
    assert.equal(h.nodes.status.textContent, 'sent');
    assert.deepEqual([h.nodes.chat.hidden, h.nodes.chat.href], [false, '/chat?lead=a']);
    assert.deepEqual(h.events, ['qw:message-sent']);
  });

  for (const [name, reply, sentence] of [
    ['busy', { status: 409, code: 'lead_busy' }, 'lead_busy'],
    ['stopped', { status: 409, code: 'session_stopped' }, 'session_stopped'],
    ['gone', { status: 404, code: 'not_found' }, 'not_found'],
    ['offline', { status: 200, fails: true }, 'network'],
  ]) {
    test(`keeps the text and says why when the lead is ${name}`, async (t) => {
      const h = setup(t, { reply, leads: [lead('a')] });
      h.type('ship it');
      await h.send();
      assert.equal(h.nodes.input.value, 'ship it');
      assert.equal(h.nodes.status.textContent, sentence);
      assert.deepEqual(h.events, []);
    });
  }

  test('keeps a message that is too long and does not send it', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.type('x'.repeat(8001));
    await h.send();
    assert.equal(h.sent.length, 0);
    assert.equal(h.nodes.status.textContent, 'text_too_long');
  });

  test('says so ahead of time when the lead is not idle, and only announces what waits for an answer', (t) => {
    const busy = setup(t, { leads: [lead('a', 'busy')] });
    assert.deepEqual([busy.nodes.send.disabled, busy.nodes.status.textContent, busy.nodes.chat.hidden], [true, 'lead_busy', true]);
    const waiting = setup(t, { leads: [lead('a', 'waiting_approval')] });
    assert.deepEqual([waiting.nodes.send.disabled, waiting.nodes.status.textContent, waiting.nodes.chat.hidden], [true, 'waiting', false]);
  });

  test('keeps what is being typed for the tab and clears the last outcome', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.type('first');
    await h.send();
    h.type('half a thought');
    assert.equal(h.store.get('qw_message_draft'), 'half a thought');
    assert.deepEqual([h.nodes.status.hidden, h.nodes.chat.hidden], [true, true]);
  });

  test('keeps saying it was sent while the lead starts working on it', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.type('ship it');
    await h.send();
    h.api.setLeads([lead('a', 'busy')]);
    assert.deepEqual([h.nodes.status.textContent, h.nodes.chat.hidden, h.nodes.send.disabled], ['sent', false, true]);
  });

  test('leaves the list alone when a refresh brings the same leads', (t) => {
    const h = setup(t, { leads: [lead('a'), lead('bb')] });
    const options = h.nodes.select.children;
    h.api.setLeads([lead('a'), lead('bb')]);
    assert.equal(h.nodes.select.children, options);
  });

  test('does not hand a restored message to another lead when its own is gone', async (t) => {
    const h = setup(t, { stored: { qw_message_draft: 'half a thought', qw_message_receiver: 'lead:zz' }, leads: [lead('a')] });
    assert.equal(h.nodes.select.value, 'lead:zz');
    assert.equal(h.nodes.status.textContent, 'not_found');
    await h.send();
    assert.equal(h.sent.length, 0);
  });

  test('brings an unsent message back after the page was left', (t) => {
    const h = setup(t, { stored: { qw_message_draft: 'half a thought' }, leads: [lead('a')] });
    assert.equal(h.nodes.input.value, 'half a thought');
    assert.equal(h.nodes.status.textContent, 'kept');
  });

  test('can be filled with a text and a receiver from outside', (t) => {
    const h = setup(t, { leads: [lead('a'), lead('bb')] });
    h.api.fill({ receiver: 'lead:bb', text: 'a draft' });
    assert.equal(h.nodes.select.value, 'lead:bb');
    assert.equal(h.nodes.input.value, 'a draft');
    assert.equal(h.sent.length, 0);
  });

  test('Enter sends, Enter of an input method does not', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.type('tiếng việt');
    const press = (extra) => h.nodes.input.fire('keydown', { key: 'Enter', shiftKey: false, isComposing: false, keyCode: 13, preventDefault() {}, ...extra });
    press({ keyCode: 229 });
    press({ shiftKey: true });
    await flush();
    assert.equal(h.sent.length, 0);
    press({});
    await flush();
    assert.equal(h.sent.length, 1);
  });
});
