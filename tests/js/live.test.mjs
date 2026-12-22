import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const live = require('../../internal/platform/web/assets/static/live.js');

function fakeElement(id, options = {}) {
  const element = {
    id,
    textContent: options.text ?? '',
    childNodes: options.children ?? [],
    replaced: null,
    classes: new Set(),
    classList: {
      toggle: (name, force) => {
        if (force) {
          element.classes.add(name);
        } else {
          element.classes.delete(name);
        }
      },
    },
    replaceChildren(...nodes) {
      element.replaced = nodes;
    },
  };
  return element;
}

function fakeDocument(elements) {
  return {
    getElementById: (id) => elements[id] ?? null,
  };
}

function fakeTimers() {
  const queue = [];
  return {
    setTimeoutFn: (task, ms) => {
      const entry = { task, ms, cleared: false };
      queue.push(entry);
      return entry;
    },
    clearTimeoutFn: (entry) => {
      entry.cleared = true;
    },
    queue,
    pending: () => queue.filter((entry) => !entry.cleared),
  };
}

describe('createDebouncer', () => {
  test('runs the task once after the delay when scheduled repeatedly', () => {
    const timers = fakeTimers();
    const debouncer = live.createDebouncer(timers.setTimeoutFn, timers.clearTimeoutFn, 1500);
    let runs = 0;

    debouncer.schedule(() => { runs += 1; });
    debouncer.schedule(() => { runs += 1; });
    debouncer.schedule(() => { runs += 1; });

    assert.equal(timers.pending().length, 1);
    assert.equal(timers.pending()[0].ms, 1500);
    timers.pending()[0].task();
    assert.equal(runs, 1);
  });

  test('caps the total wait under a steady stream of events', () => {
    const timers = fakeTimers();
    let clock = 0;
    const debouncer = live.createDebouncer(timers.setTimeoutFn, timers.clearTimeoutFn, 1500, 5000, () => clock);
    let runs = 0;

    for (clock = 0; clock <= 4000; clock += 1000) {
      debouncer.schedule(() => { runs += 1; });
    }
    clock = 4500;
    debouncer.schedule(() => { runs += 1; });

    assert.equal(timers.pending().length, 1);
    assert.equal(timers.pending()[0].ms, 500);
    timers.pending()[0].task();
    assert.equal(runs, 1);
  });

  test('a new burst after firing starts a fresh max wait window', () => {
    const timers = fakeTimers();
    let clock = 0;
    const debouncer = live.createDebouncer(timers.setTimeoutFn, timers.clearTimeoutFn, 1500, 5000, () => clock);

    debouncer.schedule(() => {});
    timers.pending()[0].task();
    clock = 20000;
    debouncer.schedule(() => {});

    assert.equal(timers.pending()[0].ms, 1500);
  });

  test('cancel clears the pending timer so nothing runs', () => {
    const timers = fakeTimers();
    const debouncer = live.createDebouncer(timers.setTimeoutFn, timers.clearTimeoutFn, 10);
    let runs = 0;

    debouncer.schedule(() => { runs += 1; });
    debouncer.cancel();

    assert.equal(timers.pending().length, 0);
    assert.equal(runs, 0);
  });

  test('cancel without a pending timer is a no-op', () => {
    const timers = fakeTimers();
    const debouncer = live.createDebouncer(timers.setTimeoutFn, timers.clearTimeoutFn, 10);

    debouncer.cancel();

    assert.equal(timers.queue.length, 0);
  });
});

describe('refreshRequest', () => {
  test('requests the current page as same-origin HTML', () => {
    const [url, init] = live.refreshRequest('/?range=today');

    assert.equal(url, '/?range=today');
    assert.deepEqual(init, { credentials: 'same-origin', headers: { Accept: 'text/html' } });
  });
});

describe('replaceLive', () => {
  test('swaps the live children of the current document with the parsed ones', () => {
    const child = { name: 'kpi' };
    const current = fakeElement('live');
    const next = fakeElement('live', { children: [child] });
    const replaced = live.replaceLive(fakeDocument({ live: current }), fakeDocument({ live: next }));

    assert.equal(replaced, true);
    assert.deepEqual(current.replaced, [child]);
  });

  test('leaves the page untouched when either side lacks the live region', () => {
    const current = fakeElement('live');

    assert.equal(live.replaceLive(fakeDocument({}), fakeDocument({ live: fakeElement('live') })), false);
    assert.equal(live.replaceLive(fakeDocument({ live: current }), fakeDocument({})), false);
    assert.equal(current.replaced, null);
  });
});

describe('syncIndicator', () => {
  test('copies the indicator text from the parsed document', () => {
    const current = fakeElement('live-indicator', { text: 'old' });
    const next = fakeElement('live-indicator', { text: '● Trực tiếp (stream)' });

    live.syncIndicator(fakeDocument({ 'live-indicator': current }), fakeDocument({ 'live-indicator': next }));

    assert.equal(current.textContent, '● Trực tiếp (stream)');
  });

  test('ignores a missing indicator on either side', () => {
    const current = fakeElement('live-indicator', { text: 'kept' });

    live.syncIndicator(fakeDocument({ 'live-indicator': current }), fakeDocument({}));
    live.syncIndicator(fakeDocument({}), fakeDocument({ 'live-indicator': fakeElement('live-indicator', { text: 'x' }) }));

    assert.equal(current.textContent, 'kept');
  });
});

describe('setOffline', () => {
  test('adds and removes the offline class on the indicator', () => {
    const indicator = fakeElement('live-indicator');

    live.setOffline(indicator, true);
    assert.equal(indicator.classes.has('is-offline'), true);

    live.setOffline(indicator, false);
    assert.equal(indicator.classes.has('is-offline'), false);
  });

  test('does nothing when the indicator is absent', () => {
    assert.doesNotThrow(() => live.setOffline(null, true));
  });
});

function fakeEnv({ html = '<main id="live"></main>', ok = true, status = 200, fetchError } = {}) {
  const liveNode = fakeElement('live');
  const indicator = fakeElement('live-indicator', { text: 'live' });
  const calls = [];
  const env = {
    location: { href: '/?range=week' },
    document: fakeDocument({ live: liveNode, 'live-indicator': indicator }),
    fetch: async (url, init) => {
      calls.push([url, init]);
      if (fetchError) {
        throw fetchError;
      }
      return { ok, status, text: async () => html };
    },
    DOMParser: class {
      parseFromString(text, type) {
        this.parsed = { text, type };
        return fakeDocument({
          live: fakeElement('live', { children: ['node'] }),
          'live-indicator': fakeElement('live-indicator', { text: 'parsed' }),
        });
      }
    },
    liveNode,
    indicator,
    calls,
  };
  return env;
}

describe('refreshLive', () => {
  test('fetches the current location and applies the parsed live region', async () => {
    const env = fakeEnv();

    await live.refreshLive(env);

    assert.deepEqual(env.calls[0][0], '/?range=week');
    assert.deepEqual(env.liveNode.replaced, ['node']);
    assert.equal(env.indicator.textContent, 'parsed');
  });

  test('rejects when the response is not ok', async () => {
    const env = fakeEnv({ ok: false, status: 500 });

    await assert.rejects(live.refreshLive(env), /refresh failed: 500/);
    assert.equal(env.liveNode.replaced, null);
  });

  test('rejects and keeps the page when the response has no live region', async () => {
    const env = fakeEnv();
    env.DOMParser = class {
      parseFromString() {
        return fakeDocument({});
      }
    };

    await assert.rejects(live.refreshLive(env), /no live region/);
    assert.equal(env.liveNode.replaced, null);
    assert.equal(env.indicator.textContent, 'live');
  });

  test('navigates to the login page when the refresh was redirected there', async () => {
    const env = fakeEnv();
    const navigated = [];
    env.location.assign = (target) => navigated.push(target);
    env.fetch = async () => ({ ok: true, status: 200, redirected: true, url: 'http://localhost/login', text: async () => '<html></html>' });

    await assert.rejects(live.refreshLive(env), /redirected to login/);
    assert.deepEqual(navigated, ['/login']);
    assert.equal(env.liveNode.replaced, null);
  });

  test('does not navigate when a redirect lands on another page', async () => {
    const env = fakeEnv();
    const navigated = [];
    env.location.assign = (target) => navigated.push(target);
    env.fetch = async () => ({ ok: true, status: 200, redirected: true, url: 'http://localhost/workspace', text: async () => '<main id="live"></main>' });

    await live.refreshLive(env);

    assert.deepEqual(navigated, []);
  });

  test('rejects when the network request fails', async () => {
    const env = fakeEnv({ fetchError: new Error('offline') });

    await assert.rejects(live.refreshLive(env), /offline/);
  });
});

function fakeStream() {
  const listeners = {};
  return {
    listeners,
    addEventListener(type, listener) {
      listeners[type] = listeners[type] ?? [];
      listeners[type].push(listener);
    },
    emit(type) {
      (listeners[type] ?? []).forEach((listener) => listener({ type }));
    },
  };
}

describe('start', () => {
  test('returns null and opens no stream when the live region is missing', () => {
    let opened = false;
    const env = {
      document: fakeDocument({}),
      EventSource: class {
        constructor() {
          opened = true;
        }
      },
    };

    assert.equal(live.start(env), null);
    assert.equal(opened, false);
  });

  test('debounces refresh events into a single refresh and marks offline on errors', async () => {
    const stream = fakeStream();
    const timers = fakeTimers();
    const env = fakeEnv();
    let fetches = 0;
    env.fetch = async () => {
      fetches += 1;
      return { ok: true, status: 200, text: async () => '<main id="live"></main>' };
    };
    env.EventSource = class {
      constructor(url) {
        this.url = url;
        Object.assign(this, stream);
      }
    };
    env.setTimeout = timers.setTimeoutFn;
    env.clearTimeout = timers.clearTimeoutFn;

    const source = live.start(env);
    assert.equal(source.url, '/api/events');

    stream.emit('agent_changed');
    stream.emit('message');
    stream.emit('tokens');
    assert.equal(timers.pending().length, 1);
    assert.equal(timers.pending()[0].ms, 1500);

    timers.pending()[0].task();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 1);

    stream.emit('error');
    assert.equal(env.indicator.classes.has('is-offline'), true);

    stream.emit('open');
    assert.equal(env.indicator.classes.has('is-offline'), false);
  });

  test('refreshes immediately on a reconnect but not on the first open', async () => {
    const stream = fakeStream();
    const env = fakeEnv();
    let fetches = 0;
    env.fetch = async () => {
      fetches += 1;
      return { ok: true, status: 200, text: async () => '<main id="live"></main>' };
    };
    env.EventSource = class {
      constructor() {
        Object.assign(this, stream);
      }
    };
    env.setTimeout = fakeTimers().setTimeoutFn;
    env.clearTimeout = fakeTimers().clearTimeoutFn;

    live.start(env);
    stream.emit('open');
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 0);

    stream.emit('error');
    stream.emit('open');
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 1);
  });

  test('marks the indicator offline when a scheduled refresh fails', async () => {
    const stream = fakeStream();
    const timers = fakeTimers();
    const env = fakeEnv({ fetchError: new Error('down') });
    env.EventSource = class {
      constructor() {
        Object.assign(this, stream);
      }
    };
    env.setTimeout = timers.setTimeoutFn;
    env.clearTimeout = timers.clearTimeoutFn;

    live.start(env);
    stream.emit('message');
    timers.pending()[0].task();
    await new Promise((resolve) => setImmediate(resolve));

    assert.equal(env.indicator.classes.has('is-offline'), true);
  });
});

describe('replaceLive details preservation', () => {
  test('keeps open details elements open by data-details-key across refreshes', () => {
    const curOpen = { open: true, getAttribute: () => 'card-1' };
    const curClosed = { open: false, getAttribute: () => 'card-2' };
    const next1 = { open: false, getAttribute: () => 'card-1' };
    const next2 = { open: false, getAttribute: () => 'card-2' };
    const currentLive = {
      ...fakeElement('live'),
      querySelectorAll: () => [curOpen, curClosed],
    };
    const nextLive = {
      ...fakeElement('live', { children: [next1, next2] }),
      querySelectorAll: () => [next1, next2],
    };

    const ok = live.replaceLive(fakeDocument({ live: currentLive }), fakeDocument({ live: nextLive }));

    assert.equal(ok, true);
    assert.equal(next1.open, true);
    assert.equal(next2.open, false);
  });
});
