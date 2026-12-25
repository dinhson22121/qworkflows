import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const message = require('../../internal/platform/web/assets/static/lead_message.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));
const lead = (id, state = 'idle', extra = {}) => ({ id, state, title: '', project: `p-${id}`, model: 'opus', startedAt: `2026-12-25T0${id.length}:00:00Z`, ...extra });
const labels = Object.fromEntries(['network', 'generic', 'lead_busy', 'lead_not_ready', 'session_stopped', 'not_found', 'text_too_long', 'unauthorized', 'companion_busy', 'companion_off', 'companion_text_too_long']
  .map((code) => [`chat.error.${code}`, code]));
Object.assign(labels, { 'ws.talk.leads': 'Leads', 'ws.message.waiting': 'waiting', 'ws.message.sent': 'sent', 'ws.message.kept': 'kept' });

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
  const names = ['form', 'name', 'select', 'input', 'send', 'status', 'chat', 'empty', 'noprojects', 'hint'];
  const nodes = Object.fromEntries(names.map((name) => [name, element()]));
  Object.assign(nodes.hint, { textContent: 'to the lead' });
  Object.assign(nodes.input, { placeholder: 'write' });
  nodes.input.getAttribute = () => 'label';
  nodes.input.setAttribute = () => {};
  const box = element({ dataset: { labels: JSON.stringify(labels) }, querySelector: (selector) => nodes[selector.slice('[data-message-'.length, -1)], dispatchEvent: (event) => events.push(event.type) });
  const store = new Map(Object.entries(stored));
  const doc = { documentElement: { lang: 'en' }, createElement: (tag) => element(tag === 'optgroup' ? { label: 'group', append(...nodes) { this.children = nodes; } } : {}), getElementById: () => null, addEventListener() {} };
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

describe('the companion as a receiver', () => {
  const companion = (extra = {}) => {
    const asked = [];
    return { asked, key: 'companion', name: 'Haiku-chan', hint: 'she only suggests', placeholder: 'ask her', inputLabel: 'to her', limit: 2000, tooLong: 'companion_text_too_long', background: true, blocked: '', send: async (text) => { asked.push(text); }, ...extra };
  };

  test('comes first, with the leads grouped after her, and changes the hint', (t) => {
    const h = setup(t, { leads: [lead('a'), lead('bb')] });
    h.api.setCompanion(companion());
    assert.equal(h.nodes.select.value, 'companion');
    assert.deepEqual(h.nodes.select.children.map((node) => node.value || node.label), ['companion', 'Leads']);
    assert.equal(h.nodes.hint.textContent, 'she only suggests');
    assert.equal(h.nodes.input.placeholder, 'ask her');
    h.nodes.select.value = 'lead:a';
    h.nodes.select.fire('change');
    assert.equal(h.nodes.hint.textContent, 'to the lead');
    assert.equal(h.nodes.input.placeholder, 'write');
  });

  test('can be written to with no lead, and the link to start one stays', (t) => {
    const h = setup(t, { leads: [] });
    h.api.setCompanion(companion());
    assert.deepEqual([h.nodes.form.hidden, h.nodes.empty.hidden], [false, false]);
  });

  test('is not shown when the agent is off', (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.api.setCompanion(null);
    assert.deepEqual([h.nodes.select.hidden, h.nodes.name.textContent, h.nodes.hint.textContent], [true, 'p-a · opus', 'to the lead']);
  });

  test('takes the message at once and leaves the box free while she thinks', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    let release;
    const her = companion({ send: () => new Promise((resolve) => { release = resolve; }) });
    h.api.setCompanion(her);
    h.type('how many?');
    await h.send();
    assert.deepEqual([h.nodes.input.value, h.nodes.input.readOnly, h.nodes.select.disabled], ['', false, false]);
    h.nodes.select.value = 'lead:a';
    h.nodes.select.fire('change');
    h.type('ship it');
    await h.send();
    assert.equal(h.sent.length, 1);
    release();
  });

  test('gives the text back with one sentence when she cannot answer', async (t) => {
    const h = setup(t, { leads: [] });
    h.api.setCompanion(companion({ send: async () => { throw Object.assign(new Error('busy'), { code: 'companion_busy' }); } }));
    h.type('how many?');
    await h.send();
    assert.equal(h.nodes.input.value, 'how many?');
    assert.equal(h.nodes.status.textContent, 'companion_busy');
  });

  test('does not repeat under the box what the bubble already shows', (t) => {
    const h = setup(t, { leads: [] });
    h.api.setCompanion(companion({ blocked: 'companion_busy', isBusyShown: true }));
    assert.deepEqual([h.nodes.send.disabled, h.nodes.status.hidden], [true, true]);
  });

  const failing = () => {
    let fail;
    const her = companion({ send: () => new Promise((resolve, reject) => { fail = () => reject(Object.assign(new Error('busy'), { code: 'companion_busy' })); }) });
    return { her, fail: async () => { fail(); await flush(); } };
  };

  test('gives her question back to her, not to the lead picked meanwhile', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    const turn = failing();
    h.api.setCompanion(turn.her);
    h.type('private');
    await h.send();
    h.nodes.select.value = 'lead:a';
    h.nodes.select.fire('change');
    await turn.fail();
    assert.deepEqual([h.nodes.input.value, h.nodes.select.value], ['private', 'companion']);
    assert.equal(h.sent.length, 0);
  });

  test('keeps her question until the box is free when something else is being written', async (t) => {
    const h = setup(t, { leads: [lead('a')] });
    const turn = failing();
    h.api.setCompanion(turn.her);
    h.type('private');
    await h.send();
    h.nodes.select.value = 'lead:a';
    h.nodes.select.fire('change');
    h.type('ship it');
    await turn.fail();
    assert.deepEqual([h.nodes.input.value, h.nodes.select.value], ['ship it', 'lead:a']);
    h.type('');
    h.nodes.select.value = 'companion';
    h.nodes.select.fire('change');
    assert.equal(h.nodes.input.value, 'private');
  });

  test('holds a shorter message limit than a lead', async (t) => {
    const h = setup(t, { leads: [] });
    const her = companion();
    h.api.setCompanion(her);
    h.type('x'.repeat(2001));
    await h.send();
    assert.equal(her.asked.length, 0);
    assert.equal(h.nodes.status.textContent, 'companion_text_too_long');
  });

  test('keeps the lead a message was being written for when she appears', (t) => {
    const h = setup(t, { leads: [lead('a')] });
    h.type('ship it');
    h.api.setCompanion(companion());
    assert.equal(h.nodes.select.value, 'lead:a');
  });

  test('never hands a question meant for her to a lead', async (t) => {
    const h = setup(t, { stored: { qw_message_draft: 'private', qw_message_receiver: 'companion' }, leads: [lead('a')] });
    await h.send();
    assert.equal(h.sent.length, 0);
    h.api.setCompanion(null);
    await h.send();
    assert.equal(h.sent.length, 0);
    assert.equal(h.nodes.status.textContent, 'companion_off');
  });
});

describe('round 10', () => {
  test('neither link shows while the number of folders is unknown', (t) => {
    const h = setup(t);
    h.api.setLeads([]);
    assert.deepEqual([h.nodes.empty.hidden, h.nodes.noprojects.hidden], [true, true]);
  });

  test('a kept draft gets its full height when the box appears', (t) => {
    const h = setup(t, { stored: { qw_message_draft: 'one\ntwo\nthree\nfour' } });
    h.nodes.input.scrollHeight = 70;
    h.api.setLeads([lead('a')], 1);
    assert.equal(h.nodes.input.style.height, '70px');
  });

  test('Sent goes away with the lead it belonged to', async (t) => {
    const h = setup(t, { leads: [lead('a'), lead('bb')] });
    h.type('hello');
    await h.send();
    assert.equal(h.nodes.chat.hidden, false);
    h.api.setLeads([lead('bb')], 1);
    assert.deepEqual([h.nodes.status.hidden, h.nodes.chat.hidden], [true, true]);
  });
});
