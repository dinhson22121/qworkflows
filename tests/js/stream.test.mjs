import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const streamMod = require('../../internal/platform/web/assets/static/stream.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));

function createFakeLocks() {
  const queues = new Map();
  const held = new Set();

  function pump(name) {
    if (held.has(name)) return;
    const queue = queues.get(name);
    if (!queue || queue.length === 0) return;
    held.add(name);
    const { cb, resolve, reject } = queue.shift();
    Promise.resolve()
      .then(() => cb())
      .then(resolve, reject)
      .finally(() => {
        held.delete(name);
        pump(name);
      });
  }

  return {
    request(name, cb) {
      return new Promise((resolve, reject) => {
        if (!queues.has(name)) queues.set(name, []);
        queues.get(name).push({ cb, resolve, reject });
        pump(name);
      });
    },
  };
}

function createChannelBus() {
  const peers = new Set();
  return class FakeBroadcastChannel {
    constructor(name) {
      this.name = name;
      this.onmessage = null;
      this.closed = false;
      peers.add(this);
    }

    postMessage(data) {
      if (this.closed) return;
      for (const peer of peers) {
        if (peer !== this && !peer.closed && peer.name === this.name && typeof peer.onmessage === 'function') {
          peer.onmessage({ data });
        }
      }
    }

    close() {
      this.closed = true;
      peers.delete(this);
    }
  };
}

function createFakeEventSourceClass() {
  const instances = [];
  class FakeEventSource {
    constructor(url) {
      this.url = url;
      this.closed = false;
      this.listeners = {};
      instances.push(this);
    }

    addEventListener(type, fn) {
      (this.listeners[type] ??= []).push(fn);
    }

    emit(type, data = '') {
      if (this.closed) return;
      for (const fn of this.listeners[type] ?? []) {
        fn({ type, data });
      }
    }

    close() {
      this.closed = true;
    }
  }
  FakeEventSource.instances = instances;
  return FakeEventSource;
}

function createEventTarget() {
  const map = new Map();
  return {
    addEventListener(type, fn) {
      if (!map.has(type)) map.set(type, new Set());
      map.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      map.get(type)?.delete(fn);
    },
    dispatch(type) {
      for (const fn of map.get(type) ?? []) {
        fn({ type });
      }
    },
  };
}

function makeTabEnv({ locks, BroadcastChannel, EventSource }) {
  const win = createEventTarget();
  const doc = createEventTarget();
  return {
    locks,
    BroadcastChannel,
    EventSource,
    window: win,
    document: doc,
  };
}

describe('QWStream owner choice, relay, takeover', () => {
  test('only the owner opens EventSource and relays events and errors to peers', async () => {
    const locks = createFakeLocks();
    const BroadcastChannel = createChannelBus();
    const EventSource = createFakeEventSourceClass();

    const tab1 = streamMod.connect(makeTabEnv({ locks, BroadcastChannel, EventSource }));
    const tab2 = streamMod.connect(makeTabEnv({ locks, BroadcastChannel, EventSource }));
    const seen1 = [];
    const seen2 = [];
    for (const type of ['open', 'error', 'agent_changed', 'message', 'tokens']) {
      tab1.addEventListener(type, (ev) => seen1.push([type, ev.data]));
      tab2.addEventListener(type, (ev) => seen2.push([type, ev.data]));
    }
    await flush();

    assert.equal(EventSource.instances.length, 1);
    assert.equal(EventSource.instances[0].url, '/api/events');

    EventSource.instances[0].emit('open');
    EventSource.instances[0].emit('message', '{"agentId":"a1","seq":1}');
    EventSource.instances[0].emit('error');
    await flush();

    assert.deepEqual(seen1, [
      ['open', ''],
      ['message', '{"agentId":"a1","seq":1}'],
      ['error', ''],
    ]);
    assert.deepEqual(seen2, [
      ['open', ''],
      ['message', '{"agentId":"a1","seq":1}'],
      ['error', ''],
    ]);

    tab1.close();
    await flush();

    assert.equal(EventSource.instances[0].closed, true);
    assert.equal(EventSource.instances.length, 2);

    EventSource.instances[1].emit('open');
    EventSource.instances[1].emit('agent_changed', '{"agentId":"a1"}');
    await flush();

    assert.deepEqual(seen2.slice(-2), [
      ['open', ''],
      ['agent_changed', '{"agentId":"a1"}'],
    ]);

    tab2.close();
  });

  test('late-joining tab receives open to catch up', async () => {
    const locks = createFakeLocks();
    const BroadcastChannel = createChannelBus();
    const EventSource = createFakeEventSourceClass();

    const tab1 = streamMod.connect(makeTabEnv({ locks, BroadcastChannel, EventSource }));
    await flush();
    EventSource.instances[0].emit('open');
    await flush();

    const tab2 = streamMod.connect(makeTabEnv({ locks, BroadcastChannel, EventSource }));
    let tab2Opens = 0;
    tab2.addEventListener('open', () => { tab2Opens += 1; });
    await flush();

    assert.equal(EventSource.instances.length, 1);
    assert.equal(tab2Opens, 1);

    tab1.close();
    tab2.close();
  });

  test('freezing or hiding the owner releases the lock so another tab takes over', async () => {
    const locks = createFakeLocks();
    const BroadcastChannel = createChannelBus();
    const EventSource = createFakeEventSourceClass();

    const env1 = makeTabEnv({ locks, BroadcastChannel, EventSource });
    const env2 = makeTabEnv({ locks, BroadcastChannel, EventSource });
    const tab1 = streamMod.connect(env1);
    const tab2 = streamMod.connect(env2);
    let tab1Opens = 0;
    let tab2Opens = 0;
    tab1.addEventListener('open', () => { tab1Opens += 1; });
    tab2.addEventListener('open', () => { tab2Opens += 1; });
    await flush();

    assert.equal(EventSource.instances.length, 1);
    EventSource.instances[0].emit('open');
    await flush();

    env1.document.dispatch('freeze');
    await flush();

    assert.equal(EventSource.instances[0].closed, true);
    assert.equal(EventSource.instances.length, 2);
    EventSource.instances[1].emit('open');
    await flush();
    assert.equal(tab2Opens, 2);

    env1.document.dispatch('resume');
    await flush();
    assert.equal(tab1Opens, 2);

    tab1.close();
    tab2.close();
  });

  test('falls back to a plain EventSource when Web Locks or BroadcastChannel are missing', () => {
    const EventSource = createFakeEventSourceClass();
    const conn = streamMod.connect({ EventSource });
    const events = [];
    conn.addEventListener('open', () => events.push('open'));
    conn.addEventListener('tokens', (ev) => events.push(ev.data));

    assert.equal(EventSource.instances.length, 1);
    EventSource.instances[0].emit('open');
    EventSource.instances[0].emit('tokens', '{"total":10}');
    assert.deepEqual(events, ['open', '{"total":10}']);

    conn.close();
    assert.equal(EventSource.instances[0].closed, true);
  });

  test('relays leads_changed to listeners on the fallback path', () => {
    const EventSource = createFakeEventSourceClass();
    const conn = streamMod.connect({ EventSource });
    const types = [];
    conn.addEventListener('leads_changed', (ev) => types.push(ev.type));

    EventSource.instances[0].emit('leads_changed', '');
    assert.deepEqual(types, ['leads_changed']);

    conn.close();
  });
});

test('a tab that joins does not make the other tabs refresh', async () => {
  const locks = createFakeLocks();
  const BroadcastChannel = createChannelBus();
  const FakeEventSource = createFakeEventSourceClass();
  const { instances } = FakeEventSource;
  const env = { locks, BroadcastChannel, EventSource: FakeEventSource };
  const owner = streamMod.connect(env);
  await flush();
  instances[0].emit('open');
  const second = streamMod.connect(env);
  await flush();
  let secondOpens = 0;
  second.addEventListener('open', () => { secondOpens += 1; });

  const third = streamMod.connect(env);
  let thirdOpens = 0;
  third.addEventListener('open', () => { thirdOpens += 1; });
  await flush();

  assert.equal(thirdOpens, 1);
  assert.equal(secondOpens, 0);
  [owner, second, third].forEach((tab) => tab.close());
});

describe('QWStream when the server refuses the stream', () => {
  function refuse(source) {
    source.readyState = 2;
    source.emit('error');
    source.readyState = 0;
  }

  function fakeTimers() {
    const pending = new Map();
    const delays = [];
    let id = 0;
    return {
      delays,
      pending,
      setTimeout(fn, ms) { pending.set(++id, fn); delays.push(ms); return id; },
      clearTimeout(timer) { pending.delete(timer); },
      async run() {
        for (const [timer, fn] of [...pending]) {
          pending.delete(timer);
          fn();
        }
        await flush();
      },
    };
  }

  function tabs(count, { locks = createFakeLocks() } = {}) {
    const EventSource = createFakeEventSourceClass();
    const BroadcastChannel = createChannelBus();
    const timers = fakeTimers();
    const opened = Array.from({ length: count }, () => streamMod.connect({
      ...makeTabEnv({ locks, BroadcastChannel, EventSource }),
      setTimeout: timers.setTimeout,
      clearTimeout: timers.clearTimeout,
    }));
    const latest = () => EventSource.instances.at(-1);
    const live = () => EventSource.instances.filter((source) => !source.closed);
    return { opened, timers, latest, live, EventSource, close: () => opened.forEach((tab) => tab.close()) };
  }

  for (const [name, options] of [['shared', {}], ['without locks', { locks: null }]]) {
    test(`${name}: reconnects with a doubling delay capped at 30 s and starts over after open`, async () => {
      const h = tabs(1, options);
      await flush();
      for (let i = 0; i < 7; i++) {
        refuse(h.latest());
        assert.equal(h.live().length, 0);
        await h.timers.run();
      }
      h.latest().emit('open');
      refuse(h.latest());

      assert.deepEqual(h.timers.delays, [1000, 2000, 4000, 8000, 16000, 30000, 30000, 1000]);
      h.close();
    });
  }

  test('the lock is released, so another tab opens the stream, and only one stays open', async () => {
    const h = tabs(3);
    await flush();
    refuse(h.latest());
    await flush();

    assert.equal(h.EventSource.instances.length, 2);
    assert.equal(h.live().length, 1);
    await h.timers.run();
    assert.equal(h.live().length, 1);
    h.close();
  });

  test('a network error that the browser retries itself is left alone', async () => {
    const h = tabs(1);
    await flush();
    h.latest().emit('error');

    assert.equal(h.latest().closed, false);
    assert.equal(h.timers.delays.length, 0);
    h.close();
  });

  test('a closed connection never reconnects', async () => {
    const h = tabs(1);
    await flush();
    refuse(h.latest());
    h.close();
    await h.timers.run();

    assert.equal(h.EventSource.instances.length, 1);
  });
});
