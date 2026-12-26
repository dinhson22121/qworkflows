import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createOverviewController } = require('../../internal/platform/web/assets/static/overview.js');
const { createPresenceDirector } = require('../../internal/platform/web/assets/static/companion-presence.js');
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

  assert.deepEqual(gestures.map((event) => [event.type, event.detail.gesture]), [['qw:companion-gesture', 'headpat']]);
});

test('the gesture of the headpat button is one the figure answers with a happy face', () => {
  const { gestures, listeners } = setup();
  const director = createPresenceDirector({ seed: 7 });

  listeners.click(press(true));
  director.trigger(gestures[0].detail.gesture);
  let pose;
  for (let i = 0; i < 20; i++) pose = director.step(0.05);

  assert.ok(pose.expressions.happy > 0.3);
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

test('look-at button toggles aria-pressed, persists to localStorage, and notifies companion', () => {
  const events = [];
  const listeners = {};
  const store = new Map();
  const attrs = {};
  const labelNode = { textContent: '' };
  const lookBtn = {
    dataset: { labelOn: 'Look at: on', labelOff: 'Look at: off' },
    setAttribute: (k, v) => { attrs[k] = v; },
    getAttribute: (k) => attrs[k],
    querySelector: () => labelNode,
  };
  const card = {
    dispatchEvent: (event) => events.push(event),
    querySelector: () => null,
  };
  const env = {
    document: {
      addEventListener: (type, fn) => { listeners[type] = fn; },
      querySelector: (sel) => (sel === '[data-ov-look]' ? lookBtn : card),
    },
    localStorage: {
      getItem: (k) => store.get(k) ?? null,
      setItem: (k, v) => store.set(k, v),
    },
    matchMedia: () => ({ matches: false }),
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } },
  };
  createOverviewController(env).start();

  assert.equal(attrs['aria-pressed'], 'true');
  assert.equal(labelNode.textContent, 'Look at: on');

  listeners.click({ target: { closest: (sel) => (sel === '[data-ov-look]' ? lookBtn : null) } });

  assert.equal(attrs['aria-pressed'], 'false');
  assert.equal(labelNode.textContent, 'Look at: off');
  assert.equal(store.get('qw-companion-look'), '0');
  assert.deepEqual(events.map((e) => [e.type, e.detail.enabled]), [['qw:companion-look', true], ['qw:companion-look', false]]);
});

test('look-at stays off when reduced motion is preferred', () => {
  const listeners = {};
  const attrs = {};
  const labelNode = { textContent: '' };
  const lookBtn = {
    dataset: { labelOn: 'Look at: on', labelOff: 'Look at: off' },
    setAttribute: (k, v) => { attrs[k] = v; },
    getAttribute: (k) => attrs[k],
    querySelector: () => labelNode,
  };
  const env = {
    document: {
      addEventListener: (type, fn) => { listeners[type] = fn; },
      querySelector: (sel) => (sel === '[data-ov-look]' ? lookBtn : null),
    },
    localStorage: { getItem: () => '1', setItem: () => {} },
    matchMedia: () => ({ matches: true }),
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } },
  };
  createOverviewController(env).start();

  assert.equal(attrs['aria-pressed'], 'false');
  assert.equal(labelNode.textContent, 'Look at: off');
});

test('a click on look-at while the figure is paused keeps the stored choice', () => {
  const store = new Map();
  const listeners = {};
  const card = {
    querySelector: () => ({ classList: { contains: () => true } }),
    addEventListener() {},
    dispatchEvent() {},
  };
  const lookBtn = { dataset: {}, setAttribute() {}, querySelector: () => null };
  createOverviewController({
    CustomEvent: class {},
    localStorage: { getItem: (key) => store.get(key) ?? null, setItem: (key, value) => store.set(key, value) },
    document: {
      querySelector: (sel) => (sel === '[data-ov-look]' ? lookBtn : card),
      addEventListener: (type, fn) => { listeners[type] = fn; },
    },
  }).start();

  listeners.click({ target: { closest: (sel) => (sel === '[data-ov-look]' ? lookBtn : null) } });

  assert.equal(store.size, 0);
});
