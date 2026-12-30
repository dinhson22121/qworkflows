import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');
const workspace = require('../../internal/platform/web/assets/static/workspace.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));

function memory() {
  const items = new Map();
  return {
    items,
    getItem: (key) => items.get(key) ?? null,
    setItem: (key, value) => items.set(key, String(value)),
    removeItem: (key) => items.delete(key),
  };
}

function composer(t, leadId, storage) {
  const previous = { fetch: globalThis.fetch };
  t.after(() => Object.assign(globalThis, previous));
  const sent = [];
  globalThis.fetch = async (url) => {
    sent.push(url);
    return { ok: true, status: 200, text: async () => '', headers: { get: () => '' } };
  };
  const listeners = {};
  const input = { value: '', style: {}, scrollHeight: 22, addEventListener: (type, fn) => { (listeners[type] ??= []).push(fn); } };
  const send = { disabled: false, addEventListener: (type, fn) => { listeners.send = fn; } };
  const nodes = { 'chat-input': input, 'chat-send': send };
  const ctx = { doc: { getElementById: (id) => nodes[id] ?? null }, win: { sessionStorage: storage }, leadId, banner: {}, setSending() {} };
  chat.bindCompose({ labels: {}, messagesUrl: `/api/leads/${leadId}/messages` }, ctx);
  const type = (text) => {
    input.value = text;
    listeners.input.forEach((fn) => fn());
  };
  return { input, listeners, sent, type };
}

test('each lead keeps its own draft and sending forgets only that one', async (t) => {
  const storage = memory();
  composer(t, 'one', storage).type('for the first');
  composer(t, 'two', storage).type('for the second');

  const again = composer(t, 'one', storage);
  assert.equal(again.input.value, 'for the first');
  again.listeners.send();
  await flush();

  assert.deepEqual(again.sent, ['/api/leads/one/messages']);
  assert.equal(composer(t, 'one', storage).input.value, '');
  assert.equal(composer(t, 'two', storage).input.value, 'for the second');
});

test('a browser that denies storage still sends', async (t) => {
  const h = composer(t, 'one', { getItem() { throw new Error('denied'); }, setItem() { throw new Error('denied'); }, removeItem() { throw new Error('denied'); } });
  h.type('hello');
  h.listeners.send();
  await flush();
  assert.equal(h.sent.length, 1);
});

function page({ search = '', address = '/workspace?lead=one', stored = {}, agentId = 'a1' } = {}) {
  const listeners = {};
  const attributes = {};
  const button = (kind, value, pressed) => {
    const own = { [`data-${kind}-choice`]: value, [pressed]: 'false' };
    return {
      own,
      hasAttribute: (name) => name in own,
      getAttribute: (name) => own[name] ?? null,
      setAttribute: (name, next) => { own[name] = next; },
    };
  };
  const tabs = ['chat', 'console', 'activity'].map((tab) => button('tab', tab, 'aria-selected'));
  const links = ['a1', 'a2'].map((id) => {
    const own = { 'data-agent-id': id };
    return { own, getAttribute: (name) => own[name] ?? null, setAttribute: (name, value) => { own[name] = value; }, removeAttribute: (name) => delete own[name] };
  });
  const host = (dataset) => ({ dataset, setAttribute: (name, value) => { attributes[name] = value; } });
  const nodes = { live: {}, 'ws-panel': host({ address, agentId }) };
  const doc = {
    getElementById: (id) => nodes[id] ?? null,
    querySelector: () => null,
    querySelectorAll: (selector) => ({ '[data-tab-choice]': tabs, 'a[data-agent-id]': links })[selector] ?? [],
    addEventListener: (type, fn) => { (listeners[type] ??= []).push(fn); },
  };
  const replaced = [];
  const sessionStorage = memory();
  Object.entries(stored).forEach(([key, value]) => sessionStorage.setItem(key, value));
  workspace.bind({ document: doc, location: { search }, history: { replaceState: (...args) => replaced.push(args[2]) }, sessionStorage });
  const click = (target) => listeners.click.forEach((fn) => fn({ target: { closest: (selector) => (target.hasAttribute(selector.slice(1, -1)) ? target : null), } }));
  const refresh = () => listeners['qw:refreshed'].forEach((fn) => fn());
  return { attributes, tabs, links, replaced, sessionStorage, click, refresh };
}

test('the address names the agent the panel shows so refreshes and back keep it', () => {
  assert.deepEqual(page().replaced, ['/workspace?lead=one']);
  assert.deepEqual(page({ search: '?agent=a' }).replaced, []);
  assert.deepEqual(page({ search: '?new=1' }).replaced, []);
  assert.deepEqual(page({ address: '' }).replaced, []);
});

test('the chosen tab is remembered', () => {
  const first = page();
  assert.equal(first.attributes['data-tab'], 'chat');

  first.click(first.tabs[1]);

  assert.equal(first.sessionStorage.getItem('qw_ws_tab'), 'console');
  assert.equal(first.tabs[1].own['aria-selected'], 'true');
  assert.equal(page({ stored: { qw_ws_tab: 'activity' } }).attributes['data-tab'], 'activity');
  assert.equal(page({ stored: { qw_ws_tab: 'nonsense' } }).attributes['data-tab'], 'chat');
});

test('the graph marks the agent the panel shows, also after a refresh', () => {
  const h = page();
  assert.equal(h.links[0].own['aria-current'], 'true');
  assert.equal('aria-current' in h.links[1].own, false);

  delete h.links[0].own['aria-current'];
  h.refresh();

  assert.equal(h.links[0].own['aria-current'], 'true');
});

test('a new lead opens on the chat tab whatever tab was used last', () => {
  const h = page({ search: '?new=1', stored: { qw_ws_tab: 'console' } });

  assert.equal(h.attributes['data-tab'], 'chat');
  assert.equal(h.sessionStorage.getItem('qw_ws_tab'), 'chat');
});
