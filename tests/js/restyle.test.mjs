import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const path = '../../internal/platform/web/assets/static/patch.js';

const styled = (lang, theme) => ({ documentElement: { getAttribute: (name) => (name === 'lang' ? lang : theme) } });

function tab({ stored = {}, fields = [], marked = null, storage = true } = {}) {
  delete require.cache[require.resolve(path)];
  const patch = require(path);
  const timers = [];
  const h = { patch, timers, reloads: 0, stored, fields, marked };
  h.doc = {
    ...styled('en', 'light'),
    querySelectorAll: () => h.fields,
    querySelector: () => h.marked,
  };
  h.win = {
    location: { reload: () => { h.reloads += 1; } },
    setTimeout: (fn) => timers.push(fn),
    clearTimeout: (id) => { timers[id - 1] = null; },
  };
  if (storage) {
    h.win.sessionStorage = {
      getItem: (key) => stored[key] ?? null,
      setItem: (key, value) => { stored[key] = value; },
      removeItem: (key) => { delete stored[key]; },
    };
  }
  h.fetched = (lang, theme) => patch.reloadWhenRestyled(h.doc, styled(lang, theme), h.win);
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

for (const [name, options, clear] of [
  ['a typed draft', { fields: [{ value: 'half a sen', defaultValue: '' }] }, (h) => { h.fields[0].value = ''; }],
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
