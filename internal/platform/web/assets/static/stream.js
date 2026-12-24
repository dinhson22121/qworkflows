(function (root) {
  'use strict';

  const STREAM_URL = '/api/events';
  const LOCK_NAME = 'qw_stream';
  const CHANNEL_NAME = 'qw_stream';
  const EVENT_TYPES = ['open', 'error', 'agent_changed', 'message', 'tokens', 'leads_changed'];
  const CLIENT_ID_RADIX = 36;

  function addListener(listeners, type, fn) {
    if (typeof fn !== 'function') return;
    if (!listeners[type]) listeners[type] = new Set();
    listeners[type].add(fn);
  }

  function emitLocal(listeners, type, data) {
    const set = listeners[type];
    if (!set) return;
    const ev = { type, data: data ?? '' };
    for (const fn of Array.from(set)) {
      fn(ev);
    }
  }

  function connectFallback(EventSourceCtor, url) {
    const listeners = {};
    const source = new EventSourceCtor(url);
    for (const type of EVENT_TYPES) {
      source.addEventListener(type, (ev) => emitLocal(listeners, type, ev?.data ?? ''));
    }
    return {
      addEventListener(type, fn) {
        addListener(listeners, type, fn);
      },
      close() {
        source.close();
        for (const key of Object.keys(listeners)) {
          listeners[key].clear();
        }
      },
    };
  }

  function connect(env) {
    const cfg = env || root;
    const EventSourceCtor = cfg.EventSource;
    const BroadcastChannelCtor = cfg.BroadcastChannel;
    const locks = cfg.locks ?? cfg.navigator?.locks;
    const url = cfg.url ?? STREAM_URL;
    const win = cfg.window ?? cfg;
    const doc = cfg.document;

    if (!locks || typeof locks.request !== 'function' || typeof BroadcastChannelCtor !== 'function') {
      return connectFallback(EventSourceCtor, url);
    }

    const clientId = Math.random().toString(CLIENT_ID_RADIX).slice(2);
    const listeners = {};
    const channel = new BroadcastChannelCtor(CHANNEL_NAME);
    let closed = false;
    let suspended = false;
    let isOwner = false;
    let requestingLock = false;
    let ownerState = null;
    let source = null;
    let releaseLock = null;

    function closeSource() {
      if (source) {
        source.close();
        source = null;
      }
    }

    function relay(type, data) {
      const payload = data ?? '';
      emitLocal(listeners, type, payload);
      if (!closed) {
        channel.postMessage({ kind: 'event', type, data: payload });
      }
    }

    function sendHello() {
      if (!closed && !suspended && !isOwner) {
        channel.postMessage({ kind: 'hello', from: clientId });
      }
    }

    function acquireLock() {
      if (closed || suspended || isOwner || requestingLock) return;
      requestingLock = true;
      Promise.resolve(locks.request(LOCK_NAME, () => new Promise((resolve) => {
        requestingLock = false;
        if (closed || suspended) {
          resolve();
          return;
        }
        isOwner = true;
        releaseLock = () => {
          const done = resolve;
          releaseLock = null;
          isOwner = false;
          ownerState = null;
          closeSource();
          done();
        };
        source = new EventSourceCtor(url);
        for (const type of EVENT_TYPES) {
          source.addEventListener(type, (ev) => {
            if (!isOwner || closed || suspended) return;
            if (type === 'open' || type === 'error') {
              ownerState = type;
            }
            relay(type, ev?.data ?? '');
          });
        }
      }))).catch(() => {
        requestingLock = false;
      });
    }

    function onSuspend() {
      if (closed || suspended) return;
      suspended = true;
      if (releaseLock) {
        releaseLock();
      }
    }

    function onResume() {
      if (closed || !suspended) return;
      suspended = false;
      acquireLock();
      Promise.resolve().then(sendHello);
    }

    channel.onmessage = (ev) => {
      const msg = ev?.data;
      if (!msg || closed || suspended) return;
      if (msg.kind === 'event' && !isOwner) {
        emitLocal(listeners, msg.type, msg.data);
        return;
      }
      if (msg.kind === 'hello' && isOwner && ownerState) {
        channel.postMessage({ kind: 'status', state: ownerState, to: msg.from });
        return;
      }
      if (msg.kind === 'status' && !isOwner && (!msg.to || msg.to === clientId)) {
        emitLocal(listeners, msg.state, '');
      }
    };

    if (win && typeof win.addEventListener === 'function') {
      win.addEventListener('pagehide', onSuspend);
      win.addEventListener('pageshow', onResume);
    }
    if (doc && typeof doc.addEventListener === 'function') {
      doc.addEventListener('freeze', onSuspend);
      doc.addEventListener('resume', onResume);
    }

    acquireLock();
    Promise.resolve().then(sendHello);

    return {
      addEventListener(type, fn) {
        addListener(listeners, type, fn);
      },
      close() {
        if (closed) return;
        closed = true;
        if (win && typeof win.removeEventListener === 'function') {
          win.removeEventListener('pagehide', onSuspend);
          win.removeEventListener('pageshow', onResume);
        }
        if (doc && typeof doc.removeEventListener === 'function') {
          doc.removeEventListener('freeze', onSuspend);
          doc.removeEventListener('resume', onResume);
        }
        if (releaseLock) {
          releaseLock();
        }
        closeSource();
        channel.close();
        for (const key of Object.keys(listeners)) {
          listeners[key].clear();
        }
      },
    };
  }

  let sharedHub = null;

  function shared(env) {
    if (!sharedHub) {
      const listeners = {};
      const conn = connect(env || root);
      let lastStatus = null;
      for (const type of EVENT_TYPES) {
        conn.addEventListener(type, (ev) => {
          if (type === 'open' || type === 'error') {
            lastStatus = type;
          }
          emitLocal(listeners, type, ev?.data ?? '');
        });
      }
      sharedHub = { listeners, conn, getLastStatus: () => lastStatus };
    }
    const mine = [];
    return {
      addEventListener(type, fn) {
        addListener(sharedHub.listeners, type, fn);
        mine.push([type, fn]);
        if (type === sharedHub.getLastStatus()) {
          Promise.resolve().then(() => fn({ type, data: '' }));
        }
      },
      close() {
        for (const [type, fn] of mine) {
          sharedHub.listeners[type]?.delete(fn);
        }
        mine.length = 0;
      },
    };
  }

  const api = { connect, shared };
  root.QWStream = api;
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
})(globalThis);
