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

test('onClick navigates agent select links in place', () => {
  const pushed = [];
  const link = {
    getAttribute(k) { return k === 'href' ? '/history?selected=ag-2' : null; },
    closest(sel) { return sel.includes('a.hist-agent-select') ? link : null; },
  };
  const ctrl = createHistoryController({
    document: { getElementById() { return null; }, addEventListener() {} },
    history: { pushState(_s, _t, url) { pushed.push(url); } },
    QWLive: { refreshLive() { return Promise.resolve(); } },
  });

  let prevented = false;
  ctrl.onClick({ target: link, button: 0, preventDefault() { prevented = true; } });
  assert.equal(prevented, true);
  assert.deepEqual(pushed, ['/history?selected=ag-2']);
});

function closeFixture({ rowSurvives = true, rowHidden = false, focusLeft = false, key = 'row:g1' } = {}) {
  const focused = [];
  const listeners = {};
  const focusable = (name, extra = {}) => ({ name, focus() { focused.push(name); }, closest: () => null, ...extra });
  const row = focusable('row', { getAttribute: () => key, closest: () => ({ hidden: rowHidden }) });
  const search = focusable('search');
  const inspector = fakeElement({ 'data-close-href': '/history?selected=none' });
  const body = { tagName: 'BODY' };
  let open = true;
  const doc = {
    body,
    activeElement: body,
    getElementById: () => null,
    querySelectorAll: (sel) => (sel === '[data-focus-key]' && rowSurvives ? [row] : []),
    addEventListener: (type, fn) => { listeners[type] = fn; },
    querySelector(sel) {
      if (sel === '.hist-inspector[data-close-href]' || sel === '.hist-inspector') return open ? inspector : null;
      if (sel === 'tr.is-selected a.hist-row-link') return open ? row : null;
      if (sel.startsWith('[data-focus-key="')) throw new SyntaxError(`bad selector ${sel}`);
      if (sel === '.hist-search-input') return search;
      return null;
    },
  };
  const ctrl = createHistoryController({
    document: doc,
    history: { pushState() {} },
    QWLive: { refreshLive: async () => true },
  });
  ctrl.start();
  ctrl.onKeyDown({ key: 'Escape', target: body });
  return {
    focused,
    refreshed() {
      open = false;
      if (focusLeft) doc.activeElement = { tagName: 'A' };
      listeners['qw:refreshed']();
      listeners['qw:refreshed']();
    },
    staleRefresh() { listeners['qw:refreshed'](); },
  };
}

for (const [name, options, expected] of [
  ['returns focus to the row of the closed selection, once', {}, ['row']],
  ['falls back to the search field when the row is gone', { rowSurvives: false }, ['search']],
  ['falls back to the search field when the row is collapsed away', { rowHidden: true }, ['search']],
  ['returns focus to a row named with quotes and backslashes', { key: 'row:group:branch:my"proj\\x' }, ['row']],
  ['leaves focus where the user put it', { focusLeft: true }, []],
]) {
  test(`closing the inspector ${name}`, () => {
    const h = closeFixture(options);
    h.staleRefresh();
    assert.deepEqual(h.focused, []);

    h.refreshed();

    assert.deepEqual(h.focused, expected);
  });
}
