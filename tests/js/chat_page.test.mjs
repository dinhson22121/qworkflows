import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
require('../../internal/platform/web/assets/static/session.js');
require('../../internal/platform/web/assets/static/chat.js');
const page = require('../../internal/platform/web/assets/static/chat_page.js');

function fakeItem(search) {
  const classes = new Set();
  return {
    search,
    classes,
    getAttribute: (name) => (name === 'data-search' ? search : null),
    classList: {
      toggle: (name, on) => { if (on) classes.add(name); else classes.delete(name); },
      contains: (name) => classes.has(name),
    },
  };
}

function fakeDoc(items, emptyNode) {
  return {
    querySelectorAll: (sel) => (sel === '.chat-thread[data-search]' ? items : []),
    getElementById: (id) => (id === 'chat-search-empty' ? emptyNode : null),
  };
}

describe('chat page search', () => {
  test('normalizes case and surrounding spaces', () => {
    assert.equal(page.normalize('  QES-149 '), 'qes-149');
    assert.equal(page.normalize(null), '');
  });

  test('matches an empty query and any substring of the thread search text', () => {
    assert.equal(page.matchesThread('opus thiepmoi qes-149', ''), true);
    assert.equal(page.matchesThread('opus thiepmoi qes-149', 'THIEP'), true);
    assert.equal(page.matchesThread('opus thiepmoi qes-149', 'haiku'), false);
  });

  test('hides non-matching threads and shows the empty notice when none match', () => {
    const match = fakeItem('lead · opus linhtinh');
    const other = fakeItem('qes-143 haiku');
    const empty = { hidden: true };
    const doc = fakeDoc([match, other], empty);

    page.applySearch(doc, 'linhtinh');
    assert.equal(other.classes.has('is-hidden'), true);
    assert.equal(match.classes.has('is-hidden'), false);
    assert.equal(empty.hidden, true);

    page.applySearch(doc, 'nothing matches this');
    assert.equal(match.classes.has('is-hidden'), true);
    assert.equal(empty.hidden, false);
  });

  test('keeps the no-match notice hidden when there are no threads at all', () => {
    const empty = { hidden: false };
    page.applySearch(fakeDoc([], empty), 'anything');
    assert.equal(empty.hidden, true);
  });
});

describe('chat page throttle', () => {
  test('runs the task once per window however many events arrive', () => {
    const scheduled = [];
    const win = { setTimeout: (fn) => { scheduled.push(fn); return scheduled.length; } };
    let runs = 0;
    const schedule = page.createThrottle(() => { runs += 1; }, win);

    schedule();
    schedule();
    schedule();
    assert.equal(scheduled.length, 1);
    scheduled[0]();
    assert.equal(runs, 1);

    schedule();
    assert.equal(scheduled.length, 2);
  });
});

describe('companion card below the wide layout', () => {
  function setup({ wide = false } = {}) {
    const attrs = new Set(['data-companion-card']);
    const card = { hasAttribute: (n) => attrs.has(n), setAttribute: (n) => attrs.add(n), removeAttribute: (n) => attrs.delete(n) };
    const media = { matches: wide, listeners: [], addEventListener(type, fn) { this.listeners.push(fn); } };
    const mounted = [];
    const previous = globalThis.QWCompanion;
    globalThis.QWCompanion = { mountCard: (env, node) => mounted.push(node) };
    const win = { matchMedia: () => media, addEventListener() {} };
    const mount = page.gateCompanion({ querySelector: () => card }, win);
    return { attrs, media, mounted, mount, restore: () => { globalThis.QWCompanion = previous; } };
  }

  test('mounts once when the drawer opens, and not again when the window widens', (t) => {
    const s = setup();
    t.after(s.restore);
    assert.equal(s.attrs.has('data-companion-card'), false);
    assert.equal(s.mounted.length, 0);

    s.mount();
    s.mount();
    s.media.matches = true;
    s.media.listeners.forEach((fn) => fn());

    assert.equal(s.mounted.length, 1);
  });

  test('mounts when the window widens', (t) => {
    const s = setup();
    t.after(s.restore);
    s.media.listeners.forEach((fn) => fn());
    assert.equal(s.mounted.length, 0);
    s.media.matches = true;
    s.media.listeners.forEach((fn) => fn());
    assert.equal(s.mounted.length, 1);
  });

  test('leaves the card to the companion script on a wide window', (t) => {
    const s = setup({ wide: true });
    t.after(s.restore);
    s.mount();
    assert.equal(s.attrs.has('data-companion-card'), true);
    assert.equal(s.mounted.length, 0);
  });

  test('the drawer toggle tells its caller when the drawer opens', () => {
    let click;
    const classes = new Set();
    const toggle = { addEventListener: (type, fn) => { click = fn; }, setAttribute() {}, focus() {} };
    const shell = { classList: { contains: (n) => classes.has(n), toggle: (n, on) => (on ? classes.add(n) : classes.delete(n)) } };
    let opened = 0;
    page.bindContextToggle({ getElementById: () => toggle, querySelector: () => shell, addEventListener() {} }, () => { opened += 1; });

    click();
    click();

    assert.equal(opened, 1);
  });
});

describe('chat page session', () => {
  function setup(t, response) {
    const assigned = [];
    const listeners = {};
    const fetched = [];
    const win = {
      QWStream: { shared: () => ({ addEventListener: (type, fn) => { listeners[type] = fn; } }) },
      fetch: async (url) => { fetched.push(url); return response; },
      location: { href: '/chat?new=1', assign: (url) => assigned.push(url) },
      DOMParser: class {},
      setTimeout: (fn) => fn(),
    };
    return { win, listeners, fetched, assigned };
  }
  const settle = () => new Promise((resolve) => setImmediate(resolve));

  test('a thread refresh that was redirected to the login page follows it', async (t) => {
    const s = setup(t, { ok: true, redirected: true, url: 'http://x/login', text: async () => '' });
    page.bindRefresh({ hidden: false }, s.win);

    s.listeners.leads_changed();
    await settle();

    assert.deepEqual(s.assigned, ['/login']);
  });
});

describe('chat page hidden and shown', () => {
  function setup({ hidden }) {
    const listeners = {};
    const fetched = [];
    const shown = [];
    const doc = { hidden, addEventListener: (type, fn) => { if (type === 'visibilitychange') shown.push(fn); } };
    const win = {
      QWStream: { shared: () => ({ addEventListener: (type, fn) => { listeners[type] = fn; } }) },
      fetch: async (url) => { fetched.push(url); return { ok: false, status: 500 }; },
      location: { href: '/chat' },
      DOMParser: class {},
      setTimeout: (fn) => fn(),
    };
    page.bindRefresh(doc, win);
    const show = async () => { doc.hidden = false; shown.forEach((fn) => fn()); await settle(); };
    return { doc, listeners, fetched, show };
  }
  const settle = () => new Promise((resolve) => setImmediate(resolve));

  test('a hidden tab catches up with one refresh when shown, however many events it missed', async () => {
    const s = setup({ hidden: true });
    for (let i = 0; i < 3; i += 1) {
      s.listeners.leads_changed();
      await settle();
    }
    assert.equal(s.fetched.length, 0);
    await s.show();
    assert.equal(s.fetched.length, 1);
    await s.show();
    assert.equal(s.fetched.length, 1);
  });

});
