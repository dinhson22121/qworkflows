import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createHubController } = require('../../internal/platform/web/assets/static/overview_hub.js');
const message = require('../../internal/platform/web/assets/static/lead_message.js');
const talk = require('../../internal/platform/web/assets/static/companion_talk.js');

function setup({ fail = false, noCard = false } = {}) {
  const calls = { replaced: [], assigned: [], refreshed: 0, events: [] };
  const card = { dispatchEvent: (event) => calls.events.push([event.type, event.detail]) };
  const listeners = {};
  const env = {
    document: { addEventListener: (type, fn) => { listeners[type] = fn; }, querySelector: () => (noCard ? null : card) },
    history: { replaceState: (_state, _title, href) => calls.replaced.push(href) },
    location: { assign: (href) => calls.assigned.push(href) },
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } },
    QWLive: {
      refreshLive: async () => {
        calls.refreshed += 1;
        if (fail) throw new Error('offline');
        return true;
      },
    },
  };
  const controller = createHubController(env);
  controller.start();
  return { controller, calls, listeners };
}

function click(matches, extra = {}) {
  const event = { prevented: false, preventDefault() { this.prevented = true; }, button: 0, ...extra };
  event.target = { closest: (selector) => (selector === matches ? { getAttribute: () => '/?work=b' } : null) };
  return event;
}

describe('choosing the work', () => {
  test('keeps the choice in the address and refreshes in place', async () => {
    const h = setup();
    const event = click('a[data-hub-work]');
    await h.listeners.click(event);
    assert.ok(event.prevented);
    assert.deepEqual(h.calls.replaced, ['/?work=b']);
    assert.equal(h.calls.refreshed, 1);
    assert.deepEqual(h.calls.assigned, []);
  });

  test('loads the page when the refresh fails', async () => {
    const h = setup({ fail: true });
    await h.controller.onClick(click('a[data-hub-work]'));
    assert.deepEqual(h.calls.assigned, ['/?work=b']);
  });

  test('leaves other clicks and new-tab clicks to the browser', () => {
    const h = setup();
    for (const event of [click('nothing'), click('a[data-hub-work]', { ctrlKey: true }), click('a[data-hub-work]', { button: 1 })]) {
      assert.equal(h.controller.onClick(event), null);
      assert.ok(!event.prevented);
    }
    assert.deepEqual(h.calls.replaced, []);
  });
});

describe('headpat', () => {
  test('asks the companion card for its happy reaction', () => {
    const h = setup();
    h.controller.onClick(click('[data-hub-pat]'));
    assert.deepEqual(h.calls.events, [['qw:companion-gesture', { gesture: 'happy' }]]);
  });

  test('does nothing without a companion card', () => {
    const h = setup({ noCard: true });
    h.controller.onClick(click('[data-hub-pat]'));
    assert.deepEqual(h.calls.events, []);
  });
});

function fakeNode(extra = {}) {
  const listeners = {};
  return {
    hidden: false, value: '', textContent: '', dataset: {}, style: {}, scrollHeight: 0, classList: { toggle() {} },
    addEventListener: (type, fn) => { listeners[type] = fn; }, fire: (type) => listeners[type]?.({}),
    setAttribute() {}, getAttribute: () => '', replaceChildren() {}, ...extra,
  };
}

describe('a message box outside the companion card', () => {
  test('tells the card that a message went out', async (t) => {
    const previous = globalThis.fetch;
    t.after(() => { globalThis.fetch = previous; });
    globalThis.fetch = async () => ({ ok: true, status: 200, text: async () => '', headers: { get: () => '' } });
    const heard = { box: [], card: [] };
    const nodes = {};
    const box = fakeNode({ dataset: { labels: '{}' }, closest: () => null, dispatchEvent: (event) => heard.box.push(event.type), querySelector: (selector) => (nodes[selector] ??= fakeNode()) });
    const card = { dispatchEvent: (event) => heard.card.push(event.type) };
    const doc = { documentElement: { lang: 'en' }, createElement: () => fakeNode(), getElementById: () => null, addEventListener() {}, querySelector: () => card };
    const api = message.bindBox({ document: doc, sessionStorage: { getItem: () => null, setItem() {} }, CustomEvent: class { constructor(type) { this.type = type; } } }, box);
    api.setLeads([{ id: 'a', state: 'idle', title: 't', model: 'opus' }], 1);
    api.fill({ text: 'go' });
    nodes['[data-message-send]'].fire('click');
    for (let i = 0; i < 4; i += 1) await new Promise((resolve) => setImmediate(resolve));
    assert.deepEqual(heard, { box: [], card: ['qw:message-sent'] });
  });

  test('finds the talk parts in the card and in the box', async () => {
    const inCard = new Set(['stage', 'bubble', 'question', 'answer', 'quiet', 'announce', 'tokens', 'limit']);
    const find = (isMine, found) => (selector) => {
      const name = selector.slice('[data-talk-'.length, -1);
      return isMine(name) ? (found[name] ??= fakeNode()) : null;
    };
    const fromCard = {};
    const fromPanel = {};
    const card = fakeNode({ querySelector: find((name) => inCard.has(name), fromCard), dispatchEvent() {} });
    const panel = { querySelector: find((name) => !inCard.has(name), fromPanel) };
    const env = {
      document: fakeNode({ hidden: true }),
      setTimeout: () => 0,
      clearTimeout() {},
    };
    const box = { setCompanion() {}, onLeads() {} };
    talk.bind(env, box, card, {}, panel);
    assert.deepEqual(Object.keys(fromPanel).sort(), ['draft', 'draft-dismiss', 'draft-name', 'draft-text', 'draft-use', 'list', 'toggle']);
    assert.equal(Object.keys(fromCard).length, inCard.size);
  });
});
