import assert from 'node:assert/strict';
import test from 'node:test';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createHistoryController } = require('../../internal/platform/web/assets/static/history.js');

const ORIGIN = 'http://app.test';

function element(attrs = {}) {
  const map = new Map(Object.entries(attrs));
  return {
    hidden: false,
    getAttribute: (k) => (map.has(k) ? String(map.get(k)) : null),
    setAttribute: (k, v) => map.set(k, String(v)),
    removeAttribute: (k) => map.delete(k),
  };
}

function harness(start = '/history') {
  const toggles = ['group:1', 'group:2'].map((id) => element({ 'data-group-toggle': id, 'aria-expanded': 'false' }));
  let rows = [];
  const listeners = {};
  const fetches = [];
  const timers = new Map();
  const offline = [];
  const live = {
    querySelectorAll: (sel) => (sel === '[data-group-toggle]' ? toggles : sel === '[data-parent-group]' ? rows : []),
  };
  const location = { href: ORIGIN + start, assign() {} };
  const move = (_s, _t, url) => { location.href = new URL(url, location.href).href; };
  const env = {
    location,
    history: { state: null, pushState: move, replaceState: move },
    setTimeout: (fn, ms) => { const id = timers.size + 1; timers.set(id, { fn, ms }); return id; },
    clearTimeout: (id) => timers.delete(id),
    addEventListener: (type, fn) => { listeners[type] = fn; },
    document: {
      getElementById: (id) => (id === 'live' ? live : id === 'live-indicator' ? {} : null),
      querySelector: () => null,
      addEventListener: (type, fn) => { listeners[type] = fn; },
    },
    QWLive: {
      setOffline: (_el, value) => offline.push(value),
      refreshLive: () => new Promise((resolve, reject) => {
        fetches.push({ url: new URL(location.href), resolve, reject });
      }),
    },
  };
  const ctrl = createHistoryController(env);
  ctrl.start();
  const open = () => new URL(location.href).searchParams.getAll('open');
  const answer = async (index, applied = true) => {
    if (applied) {
      rows = fetches[index].url.searchParams.getAll('open').map((id) => element({ 'data-parent-group': id }));
      listeners['qw:refreshed']();
    }
    fetches[index].resolve(applied);
    await new Promise((r) => setImmediate(r));
  };
  const fail = async (index) => {
    fetches[index].reject(new Error('offline'));
    await new Promise((r) => setImmediate(r));
  };
  const click = (btn) => {
    let prevented = false;
    const target = { closest: (sel) => (sel === '[data-group-toggle]' ? btn : null) };
    listeners.click({ target, button: 0, preventDefault: () => { prevented = true; } });
    return prevented;
  };
  const runTimers = () => [...timers.values()].forEach((t) => t.fn());
  const state = (i) => [toggles[i].getAttribute('aria-expanded'), toggles[i].getAttribute('aria-busy')];
  const visible = (id) => rows.some((r) => r.getAttribute('data-parent-group') === id && !r.hidden);
  return { env, ctrl, toggles, listeners, fetches, timers, offline, open, answer, fail, click, runTimers, state, visible };
}

test('opening a group flips aria-expanded at once and fetches its rows', async () => {
  const h = harness('/history?q=x');
  assert.equal(h.click(h.toggles[0]), true);
  assert.deepEqual(h.state(0), ['true', null]);
  assert.equal(h.fetches.length, 1);
  assert.deepEqual(h.open(), ['group:1']);
  assert.equal(h.fetches[0].url.searchParams.get('q'), 'x');
  await h.answer(0);
  assert.equal(h.visible('group:1'), true);
  assert.equal(h.timers.size, 0);
});

test('the loading state appears only once the load is slow', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  assert.deepEqual([...h.timers.values()].map((t) => t.ms), [150]);
  h.runTimers();
  assert.deepEqual(h.state(0), ['true', 'true']);
  await h.answer(0);
  assert.deepEqual(h.state(0), ['true', null]);
});

test('a double click leaves the group closed even when its rows arrive later', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  h.click(h.toggles[0]);
  assert.deepEqual(h.state(0), ['false', null]);
  assert.deepEqual(h.open(), []);
  assert.equal(h.timers.size, 0);
  await h.answer(0);
  assert.equal(h.visible('group:1'), false);
  assert.deepEqual(h.state(0), ['false', null]);
  assert.equal(h.fetches.length, 1);
});

test('a second group opened during a load is loaded too', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  h.click(h.toggles[1]);
  assert.equal(h.fetches.length, 1);
  await h.answer(0);
  assert.equal(h.fetches.length, 2);
  await h.answer(1);
  assert.equal(h.visible('group:1') && h.visible('group:2'), true);
  assert.equal(h.fetches.length, 2);
});

test('a load superseded by a live update is asked for again', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  await h.answer(0, false);
  assert.equal(h.fetches.length, 2);
  await h.answer(1);
  assert.equal(h.visible('group:1'), true);
});

test('a failed load closes the group and raises the error indicator', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  h.runTimers();
  await h.fail(0);
  assert.deepEqual(h.state(0), ['false', null]);
  assert.deepEqual(h.open(), []);
  assert.deepEqual(h.offline, [true]);
  h.click(h.toggles[0]);
  await h.answer(1);
  assert.equal(h.visible('group:1'), true);
  assert.deepEqual(h.offline, [true, false]);
});

test('rows already on the page are shown again without a fetch', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  await h.answer(0);
  h.click(h.toggles[0]);
  assert.equal(h.visible('group:1'), false);
  h.click(h.toggles[0]);
  assert.equal(h.visible('group:1'), true);
  assert.equal(h.fetches.length, 1);
});

test('selecting and going back keep the open groups in the address', async () => {
  const h = harness();
  h.click(h.toggles[0]);
  h.ctrl.selectInPlace('/history?selected=ag-1');
  assert.deepEqual(h.open(), ['group:1']);
  h.env.location.href = `${ORIGIN}/history`;
  h.listeners.popstate();
  assert.deepEqual(h.open(), ['group:1']);
});

test('closing a group opened by the address removes it from the address', () => {
  const h = harness('/history?open=group%3A2&open=group%3A1');
  h.toggles[0].setAttribute('aria-expanded', 'true');
  h.click(h.toggles[0]);
  assert.deepEqual(h.open(), ['group:2']);
});

test('without a way to load in place the toggle link is followed', () => {
  const h = harness();
  delete h.env.QWLive;
  assert.equal(h.click(h.toggles[0]), false);
});

test('a link that carries only its own change keeps the open groups', () => {
  const h = harness('/history?limit=200&open=group%3A2');
  h.click(h.toggles[0]);
  h.ctrl.selectInPlace('/history?limit=200&selected=ag-1');
  const url = new URL(h.env.location.href);
  assert.equal(url.searchParams.get('selected'), 'ag-1');
  assert.deepEqual(h.open().sort(), ['group:1', 'group:2']);
});

test('a group closed here stays closed when a link still names it', () => {
  const h = harness('/history?open=group%3A1');
  h.toggles[0].setAttribute('aria-expanded', 'true');
  h.click(h.toggles[0]);
  h.ctrl.selectInPlace('/history?selected=group%3A1&open=group%3A1');
  assert.deepEqual(h.open(), []);
});

test('clicking a row follows the link inside it', () => {
  const h = harness();
  const link = element({ href: '/history?selected=ag-7' });
  const row = { querySelector: (sel) => (sel === 'a.hist-row-link' ? link : null) };
  const target = { closest: (sel) => (sel === 'tr[data-group-id], tr[data-parent-group]' ? row : null) };
  h.listeners.click({ target, button: 0, preventDefault() {} });
  assert.equal(new URL(h.env.location.href).searchParams.get('selected'), 'ag-7');
});
