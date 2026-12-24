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
  ctrl.onKeyDown({ key: 'Escape', target: { tagName: 'INPUT' } });
  assert.equal(navigated, '');
  ctrl.onKeyDown({ key: 'Escape', target: { tagName: 'BODY' } });
  assert.equal(navigated, '/history?selected=none');
});

test('selectInPlace uses pushState and QWLive.refreshLive without full reload', async () => {
  const pushed = [];
  let refreshed = 0;
  let assigned = '';
  const live = { querySelectorAll() { return []; } };
  const ctrl = createHistoryController({
    document: { getElementById(id) { return id === 'live' ? live : null; }, addEventListener() {} },
    history: { pushState(_s, _t, url) { pushed.push(url); } },
    location: { assign(href) { assigned = href; } },
    QWLive: { refreshLive() { refreshed++; return Promise.resolve(); } },
  });

  ctrl.selectInPlace('/history?selected=ag-1');
  await Promise.resolve();
  assert.deepEqual(pushed, ['/history?selected=ag-1']);
  assert.equal(refreshed, 1);
  assert.equal(assigned, '');

  ctrl.onPopState();
  await Promise.resolve();
  assert.equal(refreshed, 2);
});

test('onClick leaves Cmd/Ctrl/middle clicks on row links untouched', () => {
  let prevented = false;
  let pushed = false;
  const link = {
    getAttribute(k) { return k === 'href' ? '/history?selected=ag-1' : null; },
    closest(sel) { return sel.includes('a.hist-row-link') ? link : null; },
  };
  const ctrl = createHistoryController({
    document: { getElementById() { return null; }, addEventListener() {} },
    history: { pushState() { pushed = true; } },
    QWLive: { refreshLive() { return Promise.resolve(); } },
  });

  ctrl.onClick({ target: link, metaKey: true, button: 0, preventDefault() { prevented = true; } });
  assert.equal(prevented, false);
  assert.equal(pushed, false);

  ctrl.onClick({ target: link, ctrlKey: true, button: 0, preventDefault() { prevented = true; } });
  assert.equal(prevented, false);
  assert.equal(pushed, false);

  ctrl.onClick({ target: link, button: 1, preventDefault() { prevented = true; } });
  assert.equal(prevented, false);
  assert.equal(pushed, false);

  ctrl.onClick({ target: link, button: 0, preventDefault() { prevented = true; } });
  assert.equal(prevented, true);
  assert.equal(pushed, true);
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

test('an open group stays open when a refresh re-renders its rows', () => {
  const listeners = {};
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
    addEventListener(type, handler) { listeners[type] = handler; },
  };
  const ctrl = createHistoryController({ document: doc });
  ctrl.start();
  ctrl.toggleGroup(btn);

  btn.setAttribute('aria-expanded', 'false');
  child.hidden = true;
  listeners['qw:refreshed']();

  assert.equal(btn.getAttribute('aria-expanded'), 'true');
  assert.equal(child.hidden, false);
});

test('onClick toggles description clamp and button label', () => {
  let clamped = true;
  const textEl = {
    classList: {
      toggle(cls) {
        if (cls === 'is-clamped') clamped = !clamped;
        return clamped;
      },
    },
  };
  const section = {
    querySelector(sel) { return sel === '.hist-desc-text' ? textEl : null; },
  };
  const btn = fakeElement({
    'data-desc-toggle': '',
    'data-more-label': 'Show more',
    'data-less-label': 'Show less',
    'aria-expanded': 'false',
    textContent: 'Show more',
  });
  btn.closest = (sel) => {
    if (sel === '[data-desc-toggle]') return btn;
    if (sel === '.hist-desc-section') return section;
    return null;
  };
  const ctrl = createHistoryController({
    document: { getElementById() { return null; }, addEventListener() {} },
  });

  ctrl.onClick({ target: btn, preventDefault() {} });
  assert.equal(clamped, false);
  assert.equal(btn.getAttribute('aria-expanded'), 'true');
  assert.equal(btn.textContent, 'Show less');

  ctrl.onClick({ target: btn, preventDefault() {} });
  assert.equal(clamped, true);
  assert.equal(btn.getAttribute('aria-expanded'), 'false');
  assert.equal(btn.textContent, 'Show more');
});
