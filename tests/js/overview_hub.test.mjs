import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createHubController } = require('../../internal/platform/web/assets/static/overview_hub.js');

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
