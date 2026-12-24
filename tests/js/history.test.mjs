import assert from 'node:assert/strict';
import test from 'node:test';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createHistoryController } = require('../../internal/platform/web/assets/static/history.js');

function fakeElement(attrs = {}) {
  const map = new Map(Object.entries(attrs));
  return {
    hidden: attrs.hidden ?? false,
    textContent: attrs.textContent ?? '',
    dataset: {},
    getAttribute(k) { return map.has(k) ? String(map.get(k)) : null; },
    setAttribute(k, v) { map.set(k, String(v)); },
  };
}

test('toggleGroup expands and collapses child rows and preserves state across live updates', () => {
  const btn = fakeElement({ 'data-group-toggle': 'group:1', 'aria-expanded': 'false' });
  const child = fakeElement({ 'data-parent-group': 'group:1', hidden: true });
  const live = {
    querySelectorAll(sel) {
      if (sel === '[data-group-toggle]') return [btn];
      if (sel === '[data-parent-group]') return [child];
      return [];
    },
  };
  const doc = {
    getElementById(id) { return id === 'live' ? live : null; },
    addEventListener() {},
  };

  const ctrl = createHistoryController({ document: doc });
  ctrl.toggleGroup(btn);
  assert.equal(btn.getAttribute('aria-expanded'), 'true');
  assert.equal(child.hidden, false);

  // Simulate live.js replacing DOM with server-default collapsed row.
  btn.setAttribute('aria-expanded', 'false');
  child.hidden = true;
  ctrl.applyGroupState(live);
  assert.equal(btn.getAttribute('aria-expanded'), 'true');
  assert.equal(child.hidden, false);
});

test('onKeyDown Escape navigates to inspector close href', () => {
  let navigated = '';
  const inspector = fakeElement({ 'data-close-href': '/history?selected=none' });
  const doc = {
    querySelector(sel) { return sel === '.hist-inspector[data-close-href]' ? inspector : null; },
    getElementById() { return null; },
    addEventListener() {},
  };
  const ctrl = createHistoryController({
    document: doc,
    location: { assign(href) { navigated = href; } },
  });

  ctrl.onKeyDown({ key: 'Enter' });
  assert.equal(navigated, '');
  ctrl.onKeyDown({ key: 'Escape' });
  assert.equal(navigated, '/history?selected=none');
});

test('handleCopy writes session id to clipboard and updates button label', async () => {
  let copied = '';
  const btn = fakeElement({
    'data-copy-id': 'sess-123',
    'data-copied-label': 'Copied!',
    textContent: 'Copy Session ID',
  });
  let resetFn = null;
  const ctrl = createHistoryController({
    document: { getElementById() { return null; }, addEventListener() {} },
    navigator: { clipboard: { writeText(val) { copied = val; return Promise.resolve(); } } },
    setTimeout(fn) { resetFn = fn; },
  });

  ctrl.handleCopy(btn);
  await Promise.resolve();
  assert.equal(copied, 'sess-123');
  assert.equal(btn.textContent, 'Copied!');
  assert.equal(typeof resetFn, 'function');
  resetFn();
  assert.equal(btn.textContent, 'Copy Session ID');
});
