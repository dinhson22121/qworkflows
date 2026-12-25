import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createOverviewController } = require('../../internal/platform/web/assets/static/overview.js');
const { syncRegions } = require('../../internal/platform/web/assets/static/live.js');

function setup({ noCard = false } = {}) {
  const gestures = [];
  const listeners = {};
  const card = { dispatchEvent: (event) => gestures.push(event) };
  const env = {
    document: {
      addEventListener: (type, fn) => { listeners[type] = fn; },
      querySelector: () => (noCard ? null : card),
    },
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } },
  };
  createOverviewController(env).start();
  return { gestures, listeners };
}

const press = (matches) => ({ target: { closest: (selector) => (matches ? selector : null) } });

test('a headpat makes her happy', () => {
  const { gestures, listeners } = setup();

  listeners.click(press(true));
  listeners.click(press(false));
  listeners.click({ target: null });

  assert.deepEqual(gestures.map((event) => [event.type, event.detail.gesture]), [['qw:companion-gesture', 'happy']]);
});

test('a headpat without a card does nothing', () => {
  const { gestures, listeners } = setup({ noCard: true });

  listeners.click(press(true));

  assert.equal(gestures.length, 0);
});

test('live updates refresh the totals and the insight box outside the live region', () => {
  const asked = [];
  const doc = { getElementById: (id) => { asked.push(id); return null; } };

  syncRegions(doc, doc);

  assert.ok(asked.includes('ov-head-totals'));
  assert.ok(asked.includes('ov-insight'));
});
