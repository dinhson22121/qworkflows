import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { createDocument, el } from './fake_dom.mjs';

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
    isEqualNode(other) {
      return options.markup !== undefined && other.markup === options.markup;
    },
    markup: options.markup,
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

describe('refreshRequest', () => {
  test('requests the current page as same-origin HTML', () => {
    const [url, init] = live.refreshRequest('/?range=today');

    const { signal, ...rest } = init;

    assert.equal(url, '/?range=today');
    assert.deepEqual(rest, { credentials: 'same-origin', headers: { Accept: 'text/html' } });
    assert.equal(signal instanceof AbortSignal, true);
  });
});

describe('replaceLive', () => {
  test('patches the current live region into the parsed one and reports the change', () => {
    const current = docWithRegions({ live: ['old'] });
    const next = docWithRegions({ live: ['new'] });

    assert.equal(live.replaceLive(current, next), true);
    assert.equal(current.getElementById('live').textContent, 'new');
  });

  test('reports no change when the live region already matches', () => {
    const current = docWithRegions({ live: ['same'] });

    assert.equal(live.replaceLive(current, docWithRegions({ live: ['same'] })), false);
  });

  test('leaves the page untouched when either side lacks the live region', () => {
    const current = fakeElement('live');

    assert.equal(live.replaceLive(fakeDocument({}), fakeDocument({ live: fakeElement('live') })), false);
    assert.equal(live.replaceLive(fakeDocument({ live: current }), fakeDocument({})), false);
    assert.equal(current.replaced, null);
  });
});

describe('replaceLive attributes of the live region', () => {
  const page = (classes) => {
    const doc = docWithRegions({ live: ['same'] });
    doc.getElementById('live').setAttribute('class', classes);
    return doc;
  };

  for (const [name, from, to] of [['drops', 'hist has-inspector', 'hist'], ['adds', 'hist', 'hist has-inspector']]) {
    test(`${name} a class that the refreshed page changed`, () => {
      const current = page(from);

      assert.equal(live.replaceLive(current, page(to)), true);
      assert.equal(current.getElementById('live').getAttribute('class'), to);
    });
  }
});

describe('leads_changed', () => {
  test('a leads_changed event refreshes the live region at once', async () => {
    const stream = fakeStream();
    const timers = fakeTimers();
    let clock = 0;
    const env = fakeEnv();
    env.nowFn = () => clock;
    let calls = 0;
    env.fetch = () => {
      calls += 1;
      return Promise.resolve({ ok: true, status: 200, text: async () => '<main id="live"></main>' });
    };
    env.stream = stream;
    env.setTimeout = timers.setTimeoutFn;
    env.clearTimeout = timers.clearTimeoutFn;

    live.start(env);
    stream.emit('leads_changed');
    await new Promise((resolve) => setImmediate(resolve));

    assert.equal(calls, 1);
  });
});

describe('syncRegions', () => {
  test('patches the children of the synced regions only', () => {
    const current = docWithRegions({ 'ws-companion-bubble': ['old'], unrelated: ['kept'] });
    const next = docWithRegions({ 'ws-companion-bubble': ['new'], unrelated: ['other'] });

    assert.equal(live.syncRegions(current, next), true);
    assert.equal(current.getElementById('ws-companion-bubble').textContent, 'new');
    assert.equal(current.getElementById('unrelated').textContent, 'kept');
  });

  test('keeps a region whose content is unchanged so nothing is touched', () => {
    const current = docWithRegions({ 'ws-companion-bubble': ['Mở hội thoại'] });
    const before = current.stats.mutations;

    assert.equal(live.syncRegions(current, docWithRegions({ 'ws-companion-bubble': ['Mở hội thoại'] })), false);
    assert.equal(current.stats.mutations, before);
  });

  test('ignores a region missing on either side', () => {
    const current = docWithRegions({ 'ws-head-live': ['kept'] });

    assert.equal(live.syncRegions(current, createDocument()), false);
    assert.equal(current.getElementById('ws-head-live').textContent, 'kept');
  });

  test('syncs ws-panel-delegated and ws-panel-running without touching chat input', () => {
    const current = docWithRegions({
      'ws-panel-delegated': ['old'],
      'ws-panel-running': [''],
      'chat-input': ['draft'],
    });
    const next = docWithRegions({
      'ws-panel-delegated': ['new'],
      'ws-panel-running': ['dot'],
      'chat-input': ['wiped'],
    });

    assert.equal(live.syncRegions(current, next), true);
    assert.equal(current.getElementById('ws-panel-delegated').textContent, 'new');
    assert.equal(current.getElementById('ws-panel-running').textContent, 'dot');
    assert.equal(current.getElementById('chat-input').textContent, 'draft');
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

function docWithRegions(regions) {
  const doc = createDocument();
  Object.entries(regions).forEach(([id, children]) => doc.body.appendChild(el(doc, 'DIV', { id }, children)));
  return doc;
}

function fakeEnv({ ok = true, status = 200, fetchError } = {}) {
  const document = createDocument();
  const liveNode = el(document, 'MAIN', { id: 'live' }, ['live content']);
  const indicator = el(document, 'SPAN', { id: 'live-indicator' }, ['live']);
  document.body.appendChild(liveNode);
  document.body.appendChild(indicator);
  const calls = [];
  return {
    location: { href: '/?range=week' },
    document,
    fetch: async (url, init) => {
      calls.push([url, init]);
      if (fetchError) {
        throw fetchError;
      }
      return { ok, status, text: async () => '<main id="live"></main>' };
    },
    DOMParser: class {
      parseFromString() {
        const parsed = createDocument();
        parsed.body.appendChild(el(parsed, 'MAIN', { id: 'live' }, ['node']));
        parsed.body.appendChild(el(parsed, 'SPAN', { id: 'live-indicator' }, ['parsed']));
        return parsed;
      }
    },
    liveNode,
    indicator,
    calls,
  };
}

describe('refreshLive', () => {
  test('fetches the current location and applies the parsed live region', async () => {
    const env = fakeEnv();

    await live.refreshLive(env);

    assert.deepEqual(env.calls[0][0], '/?range=week');
    assert.equal(env.liveNode.textContent, 'node');
    assert.equal(env.indicator.textContent, 'parsed');
  });

  test('announces qw:refreshed once for a refresh that changed the page and not for an unchanged one', async () => {
    const env = fakeEnv();
    const seen = [];
    env.document.addEventListener('qw:refreshed', () => seen.push(env.liveNode.textContent));

    await live.refreshLive(env);
    await live.refreshLive(env);

    assert.deepEqual(seen, ['node']);
  });

  test('rejects when the response is not ok', async () => {
    const env = fakeEnv({ ok: false, status: 500 });

    await assert.rejects(live.refreshLive(env), /refresh failed: 500/);
    assert.equal(env.liveNode.textContent, 'live content');
  });

  test('rejects and keeps the page when the response has no live region', async () => {
    const env = fakeEnv();
    env.DOMParser = class {
      parseFromString() {
        return createDocument();
      }
    };

    await assert.rejects(live.refreshLive(env), /no live region/);
    assert.equal(env.liveNode.textContent, 'live content');
    assert.equal(env.indicator.textContent, 'live');
  });

  test('navigates to the login page when the refresh was redirected there', async () => {
    const env = fakeEnv();
    const navigated = [];
    env.location.assign = (target) => navigated.push(target);
    env.fetch = async () => ({ ok: true, status: 200, redirected: true, url: 'http://localhost/login', text: async () => '<html></html>' });

    await assert.rejects(live.refreshLive(env), /redirected to login/);
    assert.deepEqual(navigated, ['/login']);
    assert.equal(env.liveNode.textContent, 'live content');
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

  test('refreshes immediately on first event, throttles following events to 1000ms, and marks offline on errors', async () => {
    const stream = fakeStream();
    const timers = fakeTimers();
    const env = fakeEnv();
    let clock = 1000;
    env.nowFn = () => clock;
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
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 1);

    clock = 1100;
    stream.emit('message');
    stream.emit('tokens');
    assert.equal(timers.pending().length, 1);
    assert.equal(timers.pending()[0].ms, 900);

    clock = 2000;
    timers.pending()[0].task();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 2);

    stream.emit('error');
    assert.equal(env.indicator.classList.contains('is-offline'), true);

    stream.emit('open');
    assert.equal(env.indicator.classList.contains('is-offline'), false);
  });

  test('refreshes immediately on a reconnect but not on the first open', async () => {
    const stream = fakeStream();
    const env = fakeEnv();
    let fetches = 0;
    env.fetch = async (url, init = {}) => {
      if (init.cache !== 'no-store') fetches += 1;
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
    await new Promise((resolve) => setImmediate(resolve));

    assert.equal(env.indicator.classList.contains('is-offline'), true);
  });

  test('never runs two refreshes in flight and runs exactly one more for events during a fetch', async () => {
    const stream = fakeStream();
    const timers = fakeTimers();
    const env = fakeEnv();
    let clock = 1000;
    env.nowFn = () => clock;
    const resolvers = [];
    env.fetch = () => new Promise((resolve) => {
      resolvers.push(() => resolve({ ok: true, status: 200, text: async () => '<main id="live"></main>' }));
    });
    env.stream = stream;
    env.setTimeout = timers.setTimeoutFn;
    env.clearTimeout = timers.clearTimeoutFn;

    live.start(env);
    stream.emit('agent_changed');
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(resolvers.length, 1);

    stream.emit('message');
    stream.emit('tokens');
    stream.emit('agent_changed');
    assert.equal(resolvers.length, 1);

    clock = 2100;
    resolvers[0]();
    await new Promise((resolve) => setImmediate(resolve));
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(resolvers.length, 2);

    resolvers[1]();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(resolvers.length, 2);
  });

  test('does not refresh while hidden and refreshes once when becoming visible', async () => {
    const stream = fakeStream();
    const env = fakeEnv();
    let visHandler = null;
    env.document.hidden = true;
    env.document.addEventListener = (type, fn) => {
      if (type === 'visibilitychange') visHandler = fn;
    };
    let fetches = 0;
    env.fetch = async () => {
      fetches += 1;
      return { ok: true, status: 200, text: async () => '<main id="live"></main>' };
    };
    env.stream = stream;
    env.setTimeout = fakeTimers().setTimeoutFn;
    env.clearTimeout = fakeTimers().clearTimeoutFn;

    live.start(env);
    stream.emit('agent_changed');
    stream.emit('message');
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 0);

    env.document.hidden = false;
    visHandler();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 1);
  });
});

describe('replaceLive focus and scroll preservation', () => {
  test('keeps focus and the text selection on an input that moves inside #live', () => {
    const currentDoc = docWithRegions({});
    const link = el(currentDoc, 'A', { href: '/a' }, ['a']);
    const input = el(currentDoc, 'INPUT', { name: 'q' });
    input.setSelectionRange = (start, end) => Object.assign(input, { selectionStart: start, selectionEnd: end });
    input.selectionStart = 2;
    input.selectionEnd = 3;
    const region = el(currentDoc, 'DIV', { id: 'live' }, [link, input]);
    currentDoc.body.appendChild(region);
    currentDoc.activeElement = input;
    const nextDoc = docWithRegions({});
    const nextInput = el(nextDoc, 'INPUT', { name: 'q' });
    nextDoc.body.appendChild(el(nextDoc, 'DIV', { id: 'live' }, [nextInput, el(nextDoc, 'A', { href: '/a' }, ['a'])]));

    live.replaceLive(currentDoc, nextDoc);

    assert.equal(region.childNodes[0], input);
    assert.equal(currentDoc.activeElement, input);
    assert.equal(input.selectionStart, 2);
    assert.equal(input.selectionEnd, 3);
  });

  test('keeps focus on the same link when a sibling is inserted before it', () => {
    const currentDoc = docWithRegions({});
    const link = el(currentDoc, 'A', { href: '/a' }, ['a']);
    currentDoc.body.appendChild(el(currentDoc, 'DIV', { id: 'live' }, [link]));
    currentDoc.activeElement = link;
    const nextDoc = docWithRegions({});
    nextDoc.body.appendChild(el(nextDoc, 'DIV', { id: 'live' }, [el(nextDoc, 'P', {}, ['new']), el(nextDoc, 'A', { href: '/a' }, ['a'])]));

    live.replaceLive(currentDoc, nextDoc);

    assert.equal(currentDoc.activeElement, link);
    assert.equal(currentDoc.getElementById('live').childNodes[1], link);
  });

  test('keeps the scroll positions of #live and of a scroll container inside it', () => {
    const currentDoc = docWithRegions({});
    const scroller = el(currentDoc, 'DIV', { id: 'scroller' }, ['old']);
    scroller.scrollTop = 90;
    const region = el(currentDoc, 'DIV', { id: 'live' }, [scroller]);
    region.scrollTop = 240;
    currentDoc.body.appendChild(region);
    const nextDoc = docWithRegions({ live: [] });
    nextDoc.getElementById('live').appendChild(el(nextDoc, 'DIV', { id: 'scroller' }, ['new']));

    live.replaceLive(currentDoc, nextDoc);

    assert.equal(region.scrollTop, 240);
    assert.equal(region.childNodes[0], scroller);
    assert.equal(scroller.scrollTop, 90);
    assert.equal(scroller.textContent, 'new');
  });
});

describe('duration ticker format', () => {
  test('formats hours, minutes, and seconds matching Go i18n Duration', () => {
    const en = { hours: '%dh %dm', minutes: '%dm', seconds: '%ds' };
    const vi = { hours: '%dg %dp', minutes: '%dp', seconds: '%ds' };

    assert.equal(live.formatDuration(-5000, en), '0s');
    assert.equal(live.formatDuration(45000, en), '45s');
    assert.equal(live.formatDuration(5 * 60 * 1000 + 30 * 1000, en), '5m');
    assert.equal(live.formatDuration(2 * 3600 * 1000 + 15 * 60 * 1000 + 9000, en), '2h 15m');
    assert.equal(live.formatDuration(2 * 3600 * 1000 + 15 * 60 * 1000, vi), '2g 15p');
  });

  test('updates [data-since] elements and leaves text alone when body patterns are missing', () => {
    const node = { textContent: 'initial', getAttribute: () => '10000' };
    const docNoPatterns = { body: { dataset: {} }, querySelectorAll: () => [node] };
    live.tickDurations(docNoPatterns, 75000);
    assert.equal(node.textContent, 'initial');

    const docWithPatterns = {
      body: { dataset: { durationHours: '%dh %dm', durationMinutes: '%dm', durationSeconds: '%ds' } },
      querySelectorAll: () => [node],
    };
    live.tickDurations(docWithPatterns, 75000);
    assert.equal(node.textContent, '1m');
  });
});

describe('replaceLive details preservation', () => {
  test('keeps a details element the user opened open across refreshes', () => {
    const currentDoc = docWithRegions({});
    const details = el(currentDoc, 'DETAILS', { 'data-details-key': 'card-1', open: '' }, ['old']);
    currentDoc.body.appendChild(el(currentDoc, 'DIV', { id: 'live' }, [details]));
    const nextDoc = docWithRegions({});
    nextDoc.body.appendChild(el(nextDoc, 'DIV', { id: 'live' }, [el(nextDoc, 'DETAILS', { 'data-details-key': 'card-1' }, ['new'])]));

    assert.equal(live.replaceLive(currentDoc, nextDoc), true);
    assert.equal(details.hasAttribute('open'), true);
    assert.equal(details.textContent, 'new');
  });
});

function liveHtmlParser() {
  return class {
    parseFromString(html) {
      const parsed = createDocument();
      parsed.body.appendChild(el(parsed, 'MAIN', { id: 'live' }, [html]));
      return parsed;
    }
  };
}

function pendingLiveEnv() {
  const env = fakeEnv();
  env.DOMParser = liveHtmlParser();
  env.pending = [];
  env.fetch = (url) => new Promise((resolve, reject) => {
    env.pending.push({ url, resolve: (html) => resolve({ ok: true, status: 200, url, redirected: false, text: async () => html }), reject });
  });
  return env;
}

describe('refreshLive ordering', () => {
  test('a response for an earlier selection does not overwrite a newer one that arrived first', async () => {
    const env = pendingLiveEnv();
    env.location.href = '/history?a=2';
    const older = live.refreshLive(env);
    env.location.href = '/history?a=1';
    const newer = live.refreshLive(env);

    env.pending[1].resolve('a=1 page');
    await newer;
    env.pending[0].resolve('a=2 page');
    await older;

    assert.equal(env.liveNode.textContent, 'a=1 page');
  });

  test('an earlier response that arrives first is ignored while the newer selection is on its way', async () => {
    const env = pendingLiveEnv();
    env.location.href = '/workspace?agent=old';
    const scheduled = live.refreshLive(env);
    env.location.href = '/workspace?agent=new';
    const selection = live.refreshLive(env);

    env.pending[0].resolve('old selection');
    assert.equal(await scheduled, false);
    assert.notEqual(env.liveNode.textContent, 'old selection');
    env.pending[1].resolve('new selection');
    assert.equal(await selection, true);

    assert.equal(env.liveNode.textContent, 'new selection');
  });

  test('a failure of a superseded request does not report the page offline', async () => {
    const env = pendingLiveEnv();
    const stale = live.refreshLive(env);
    const current = live.refreshLive(env);

    env.pending[0].reject(new Error('network down'));
    assert.equal(await stale, false);
    env.pending[1].resolve('current page');
    assert.equal(await current, true);
  });
});
