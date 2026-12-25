import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));
const LABELS = { 'chat.error.not_found': 'GONE', 'chat.stream.closed': 'LOST' };
const listed = (...ids) => () => ({ ok: true, status: 200, json: async () => ({ leads: ids.map((id) => ({ id })) }) });
const down = () => { throw new TypeError('offline'); };

function harness(t, respond, { hidden = false } = {}) {
  const previous = { EventSource: globalThis.EventSource, setTimeout: globalThis.setTimeout, clearTimeout: globalThis.clearTimeout, fetch: globalThis.fetch, location: globalThis.location };
  t.after(() => Object.assign(globalThis, previous));
  const created = [];
  const delays = [];
  const timers = new Map();
  const listeners = new Map();
  let nextId = 1;
  let answer = respond;
  globalThis.EventSource = class {
    constructor(url) { Object.assign(this, { url, listeners: {}, readyState: 1, closed: false }); created.push(this); }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed = true; this.readyState = 2; }
  };
  globalThis.setTimeout = (fn, ms) => { const id = nextId++; timers.set(id, { fn, ms }); return id; };
  globalThis.clearTimeout = (id) => timers.delete(id);
  globalThis.fetch = async (url) => (url === '/api/leads' ? answer() : { ok: true, status: 200 });
  const doc = { hidden, getElementById: () => null, addEventListener: (type, fn) => listeners.set(type, fn), removeEventListener() {} };
  const states = [];
  let settled = 0;
  const banner = { textContent: '', hidden: true };
  chat.bindStream({ leadId: 'l1', streamUrl: '/s', labels: LABELS }, { doc, banner, dispatch() {}, setState: (s) => states.push(s), settle: () => { settled += 1; } });
  const fail = async (readyState) => {
    const stream = created.at(-1);
    stream.readyState = readyState;
    stream.listeners.error();
    await flush();
  };
  const tick = async () => {
    for (const [id, timer] of [...timers]) {
      timers.delete(id);
      delays.push(timer.ms);
      timer.fn();
      await flush();
    }
  };
  return {
    created, delays, timers, states, banner, fail, tick,
    settled: () => settled,
    respond: (next) => { answer = next; },
    publish: (leads) => listeners.get('qw:leads')({ detail: leads }),
    setHidden: (value) => { doc.hidden = value; listeners.get('visibilitychange')(); },
  };
}

describe('lead stream reconnect', () => {
  test('retries with a doubling delay capped at 30 s while the server is down', async (t) => {
    const h = harness(t, down);
    await h.fail(0);
    for (let i = 0; i < 7; i++) await h.tick();
    assert.deepEqual(h.delays, [1000, 2000, 4000, 8000, 16000, 30000, 30000]);
    assert.equal(h.created.length, 1);
    assert.equal(h.banner.textContent, 'LOST');
  });

  test('reopens when the lead is still listed and starts again at 1 s', async (t) => {
    const h = harness(t, down);
    await h.fail(0);
    await h.tick();
    h.respond(listed('l1'));
    await h.tick();
    assert.equal(h.created.length, 2);
    h.created[1].listeners.info({ data: JSON.stringify({ state: 'idle' }) });
    assert.equal(h.banner.hidden, true);
    await h.fail(2);
    await h.tick();
    assert.equal(h.delays.at(-1), 1000);
  });

  test('settles the open cards when the lead stops and the stream ends', (t) => {
    const h = harness(t, down);
    h.created[0].listeners.end();
    assert.equal(h.settled(), 1);
    assert.equal(h.created[0].closed, true);
  });

  test('says the lead is gone and stops retrying', async (t) => {
    const h = harness(t, listed('other'));
    await h.fail(2);
    await h.tick();
    assert.equal(h.banner.textContent, 'GONE');
    assert.deepEqual(h.states, ['stopped']);
    assert.equal(h.settled(), 1);
    assert.equal(h.timers.size, 0);
    h.setHidden(false);
    assert.equal(h.created.length, 1);
  });

  test('a finished lead that a restarted server no longer lists is reported gone', (t) => {
    const h = harness(t, listed('l1'));
    h.created[0].listeners.end({ data: '{}' });
    h.publish([{ id: 'l1' }]);
    assert.equal(h.banner.hidden, true);
    h.publish([]);
    assert.equal(h.banner.textContent, 'GONE');
  });

  test('does not look the lead up or reopen while the tab is hidden', async (t) => {
    let asked = 0;
    const h = harness(t, () => { asked += 1; return listed('l1')(); });
    await h.fail(2);
    h.setHidden(true);
    await h.tick();
    assert.equal(asked, 0);
    assert.equal(h.created.length, 1);
  });

  test('goes to /login only when the session ended', async (t) => {
    const assigned = [];
    globalThis.location = { assign: (url) => assigned.push(url) };
    const h = harness(t, () => ({ ok: false, status: 503 }));
    await h.fail(2);
    await h.tick();
    assert.deepEqual(assigned, []);
    h.respond(() => ({ ok: false, status: 401 }));
    await h.tick();
    assert.deepEqual(assigned, ['/login']);
  });

  test('a tab that is hidden from the start opens no stream until it is shown', (t) => {
    const h = harness(t, listed('l1'), { hidden: true });
    assert.equal(h.created.length, 0);
    h.setHidden(false);
    assert.equal(h.created.length, 1);
  });
});

test('a context refresh that was redirected to the login page follows it', async () => {
  const assigned = [];
  const win = {
    fetch: async () => ({ ok: true, status: 200, redirected: true, url: 'http://x/login', text: async () => '' }),
    DOMParser: class { parseFromString() { throw new Error('the login page was read as a chat page'); } },
    location: { href: '/chat?lead=l', assign: (url) => assigned.push(url) },
  };
  await chat.refreshContext({}, win);
  assert.deepEqual(assigned, ['/login']);
});
