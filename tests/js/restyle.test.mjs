import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const path = '../../internal/platform/web/assets/static/patch.js';

const styled = (lang, theme, version = 'v1') => ({ documentElement: { getAttribute: (name) => ({ lang, 'data-theme': theme, 'data-version': version })[name] ?? null } });

function loadPatch(style, sessionStorage) {
  const before = ['document', 'sessionStorage'].map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  Object.defineProperty(globalThis, 'document', { configurable: true, value: styled(...style) });
  Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: sessionStorage });
  delete require.cache[require.resolve(path)];
  const patch = require(path);
  for (const [name, descriptor] of before) {
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else delete globalThis[name];
  }
  return patch;
}

function tab({ stored = {}, fields = [], selects = [], marked = null, storage = true, style = ['en', 'light'] } = {}) {
  const session = storage ? {
    getItem: (key) => stored[key] ?? null,
    setItem: (key, value) => { stored[key] = value; },
    removeItem: (key) => { delete stored[key]; },
  } : undefined;
  const patch = loadPatch(style, session);
  const timers = [];
  const h = { patch, timers, reloads: 0, stored, fields, selects, marked };
  h.doc = {
    ...styled(...style),
    querySelectorAll: (selector) => (selector === 'select' ? h.selects : h.fields).filter((field) => !field.kind || selector.includes(field.kind)),
    querySelector: () => h.marked,
  };
  h.win = {
    location: { reload: () => { h.reloads += 1; } },
    setTimeout: (fn) => timers.push(fn),
    clearTimeout: (id) => { timers[id - 1] = null; },
  };
  if (session) h.win.sessionStorage = session;
  h.fetched = (lang, theme, version) => patch.reloadWhenRestyled(h.doc, styled(lang, theme, version), h.win);
  h.tick = () => timers.splice(0).forEach((fn) => fn?.());
  return h;
}

test('a page fetched in the same language and theme reloads nothing', () => {
  const h = tab();
  assert.equal(h.fetched('en', 'light'), false);
  assert.equal(h.reloads, 0);
});

for (const [name, lang, theme] of [['language', 'vi', 'light'], ['theme', 'en', 'dark']]) {
  test(`another ${name} reloads the tab`, () => {
    const h = tab();
    assert.equal(h.fetched(lang, theme), true);
    assert.equal(h.reloads, 1);
  });
}

test('a newer version of the app reloads the tab once', () => {
  const h = tab();
  assert.equal(h.fetched('en', 'light', 'v2'), true);
  assert.equal(h.fetched('en', 'light', 'v2'), false);
  assert.equal(h.reloads, 1);
});

test('a newer version waits until the typed draft is gone', () => {
  const h = tab({ fields: [{ value: 'half a sen', defaultValue: '' }] });
  assert.equal(h.fetched('en', 'light', 'v2'), true);
  assert.equal(h.reloads, 0);
  h.fields[0].value = '';
  h.tick();
  assert.equal(h.reloads, 1);
});

test('a filter that the page came with does not hold up the reload', () => {
  const h = tab({ selects: [{ selectedIndex: 1, options: [{}, { defaultSelected: true }] }] });
  assert.equal(h.fetched('vi', 'light'), true);
  assert.equal(h.reloads, 1);
});

for (const [name, options, clear] of [
  ['a typed draft', { fields: [{ value: 'half a sen', defaultValue: '' }] }, (h) => { h.fields[0].value = ''; }],
  ['a typed budget', { fields: [{ kind: 'input[type="number"]', value: '99.5', defaultValue: '' }] }, (h) => { h.fields[0].value = ''; }],
  ['another project picked', { selects: [{ selectedIndex: 1, options: [{}, {}] }] }, (h) => { h.selects[0].selectedIndex = 0; }],
  ['a picked answer or an open dialog', { marked: {} }, (h) => { h.marked = null; }],
]) {
  test(`with ${name} the reload waits until it is gone`, () => {
    const h = tab(options);
    assert.equal(h.fetched('vi', 'light'), true);
    assert.equal(h.fetched('vi', 'light'), true);
    assert.equal(h.timers.length, 1);
    h.tick();
    assert.equal(h.reloads, 0);
    clear(h);
    h.tick();
    assert.equal(h.reloads, 1);
  });
}

test('a change taken back while waiting cancels the reload', () => {
  const h = tab({ fields: [{ value: 'x', defaultValue: '' }] });
  h.fetched('vi', 'light');
  assert.equal(h.fetched('en', 'light'), false);
  h.fields[0].value = '';
  h.tick();
  assert.equal(h.reloads, 0);
});

test('a reload that did not help is not repeated', () => {
  const stored = {};
  tab({ stored }).fetched('vi', 'light');
  const again = tab({ stored });
  assert.equal(again.fetched('vi', 'light'), false);
  assert.equal(again.reloads, 0);
});

test('switching back later reloads again', () => {
  const stored = {};
  tab({ stored }).fetched('vi', 'light');
  tab({ stored }).fetched('en', 'light');
  const h = tab({ stored });
  assert.equal(h.fetched('vi', 'light'), true);
});

test('without session storage nothing reloads, so nothing can loop', () => {
  const h = tab({ storage: false });
  assert.equal(h.fetched('vi', 'light'), false);
  assert.equal(h.reloads, 0);
});

const EN = ['en', 'light'];
const VI = ['vi', 'light'];

test('switching there and back reloads every time, with and without an update in between', () => {
  for (const update of [false, true]) {
    const stored = {};
    const load = (style) => {
      const h = tab({ stored, style });
      if (update) h.fetched(...style);
      return h;
    };
    for (let round = 0; round < 3; round += 1) {
      assert.equal(load(EN).fetched(...VI), true);
      load(VI);
      load(EN);
    }
  }
});

for (const [name, chosen] of [['the wanted style', VI], ['a third style', ['en', 'dark']]]) {
  test(`after a reload that did not help, picking ${name} by hand lets the same switch reload again`, () => {
    const stored = {};
    tab({ stored }).fetched(...VI);
    assert.equal(tab({ stored }).fetched(...VI), false);
    tab({ stored, style: chosen });
    const h = tab({ stored });
    assert.equal(h.fetched(...VI), true);
    assert.equal(h.reloads, 1);
  });
}
