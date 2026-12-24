import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const session = require('../../internal/platform/web/assets/static/session.js');

function responseWith(status, redirectedTo = '') {
  return { status, redirected: redirectedTo !== '', url: redirectedTo || 'http://localhost/api/leads' };
}

function fakeWindow() {
  const calls = [];
  return { calls, location: { assign: (url) => calls.push(url) } };
}

describe('sign-out detection', () => {
  test('401 and a redirect to the sign-in page are signed out, other responses are not', () => {
    assert.equal(session.isSignedOut(responseWith(401)), true);
    assert.equal(session.isSignedOut(responseWith(200, 'http://localhost/login')), true);
    assert.equal(session.isSignedOut(responseWith(200, 'http://localhost/other')), false);
    assert.equal(session.isSignedOut(responseWith(200)), false);
    assert.equal(session.isSignedOut(responseWith(503)), false);
  });

  test('redirectIfSignedOut sends the page to /login once and only when signed out', () => {
    const win = fakeWindow();
    assert.equal(session.redirectIfSignedOut(responseWith(503), win), false);
    assert.equal(session.redirectIfSignedOut(responseWith(401), win), true);
    assert.deepEqual(win.calls, ['/login']);
  });

  test('a probe of a restarting server (network failure, 503) never leads to /login', async () => {
    const win = fakeWindow();
    const down = async () => { throw new TypeError('Failed to fetch'); };
    const unavailable = async () => responseWith(503);

    assert.equal(await session.probeSession(down, win), false);
    assert.equal(await session.probeSession(unavailable, win), false);
    assert.deepEqual(win.calls, []);
  });

  test('a probe that finds the session gone goes to /login', async () => {
    const win = fakeWindow();
    const expired = async () => responseWith(401);

    assert.equal(await session.probeSession(expired, win), true);
    assert.deepEqual(win.calls, ['/login']);
  });
});

describe('session probe', () => {
  test('asks the cheap session endpoint, not the page or a list', async () => {
    const seen = [];
    const ok = async (url) => { seen.push(url); return responseWith(204); };

    assert.equal(await session.probeSession(ok, fakeWindow()), false);
    assert.deepEqual(seen, ['/api/session']);
  });

  test('a hanging probe gives up after the request timeout and never redirects', async () => {
    let fire = null;
    const timers = { setTimeout: (fn) => { fire = fn; return 1; }, clearTimeout: () => {} };
    const win = fakeWindow();
    const hanging = (url, init) => new Promise((_, reject) => {
      init.signal.addEventListener('abort', () => reject(new Error('aborted')));
    });

    const pending = session.probeSession(hanging, win, timers);
    fire();

    assert.equal(await pending, false);
    assert.deepEqual(win.calls, []);
  });

  test('concurrent probes share one request and a later probe makes a new one', async () => {
    let calls = 0;
    let release = null;
    const slow = () => { calls += 1; return new Promise((resolve) => { release = () => resolve(responseWith(204)); }); };
    const win = fakeWindow();

    const first = session.probeSession(slow, win);
    const second = session.probeSession(slow, win);
    release();
    assert.deepEqual(await Promise.all([first, second]), [false, false]);
    assert.equal(calls, 1);

    const again = session.probeSession(async () => responseWith(401), win);
    assert.equal(await again, true);
    assert.equal(calls, 1);
  });
});

describe('request timeout', () => {
  test('a hanging request is aborted and rejects after the timeout', async () => {
    let fire = null;
    const timers = { setTimeout: (fn) => { fire = fn; return 1; }, clearTimeout: () => {} };
    const hanging = (url, init) => new Promise((_, reject) => {
      init.signal.addEventListener('abort', () => reject(new Error('aborted')));
    });

    const pending = session.fetchWithTimeout(hanging, '/api/x', { method: 'POST' }, timers);
    fire();

    await assert.rejects(pending, /aborted/);
  });
});

describe('pause while hidden', () => {
  function fakeDocument() {
    const listeners = new Set();
    return {
      hidden: false,
      addEventListener: (type, fn) => { if (type === 'visibilitychange') listeners.add(fn); },
      removeEventListener: (type, fn) => listeners.delete(fn),
      setHidden(value) {
        this.hidden = value;
        for (const fn of listeners) fn();
      },
      listenerCount: () => listeners.size,
    };
  }

  function fakeTimers() {
    const pending = new Map();
    let next = 1;
    return {
      setTimeout: (fn) => { const id = next++; pending.set(id, fn); return id; },
      clearTimeout: (id) => pending.delete(id),
      run: () => { for (const [id, fn] of [...pending]) { pending.delete(id); fn(); } },
      count: () => pending.size,
    };
  }

  test('pauses after the delay when hidden and resumes when shown again', () => {
    const doc = fakeDocument();
    const timers = fakeTimers();
    const events = [];
    session.pauseWhenHidden({ doc, timers, delay: 5000, pause: () => events.push('pause'), resume: () => events.push('resume') });

    doc.setHidden(true);
    timers.run();
    doc.setHidden(false);

    assert.deepEqual(events, ['pause', 'resume']);
  });

  test('a short hide does not pause the stream', () => {
    const doc = fakeDocument();
    const timers = fakeTimers();
    const events = [];
    session.pauseWhenHidden({ doc, timers, delay: 5000, pause: () => events.push('pause'), resume: () => events.push('resume') });

    doc.setHidden(true);
    doc.setHidden(false);
    timers.run();

    assert.deepEqual(events, ['resume']);
  });

  test('the returned function removes the listener and any pending pause', () => {
    const doc = fakeDocument();
    const timers = fakeTimers();
    const events = [];
    const stop = session.pauseWhenHidden({ doc, timers, delay: 5000, pause: () => events.push('pause'), resume: () => {} });

    doc.setHidden(true);
    stop();
    timers.run();

    assert.equal(doc.listenerCount(), 0);
    assert.deepEqual(events, []);
  });

  test('a document that is already hidden when the stream binds pauses after the delay', () => {
    const doc = fakeDocument();
    doc.hidden = true;
    const timers = fakeTimers();
    const events = [];
    session.pauseWhenHidden({ doc, timers, delay: 5000, pause: () => events.push('pause'), resume: () => events.push('resume') });

    timers.run();

    assert.deepEqual(events, ['pause']);
  });

  test('a document without listeners is left alone', () => {
    const stop = session.pauseWhenHidden({ doc: {}, pause: () => {}, resume: () => {} });
    assert.equal(typeof stop, 'function');
    stop();
  });
});
