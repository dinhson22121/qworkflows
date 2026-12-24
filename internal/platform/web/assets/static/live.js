(function (root) {
  const THROTTLE_MS = 300;
  const TICKER_MS = 1000;
  const STREAM_URL = '/api/events';
  const LIVE_ID = 'live';
  const INDICATOR_ID = 'live-indicator';
  const OFFLINE_CLASS = 'is-offline';
  const HTML_ACCEPT = 'text/html';
  const LOGIN_PATH = '/login';
  const REFRESH_EVENTS = ['agent_changed', 'message', 'tokens'];

  function createDebouncer(setTimeoutFn, clearTimeoutFn, ms, maxWaitMs, nowFn = Date.now) {
    let timer = null;
    let firstScheduledAt = null;
    function clear() {
      if (timer !== null) {
        clearTimeoutFn(timer);
      }
      timer = null;
    }
    return {
      schedule(task) {
        const now = nowFn();
        if (firstScheduledAt === null) {
          firstScheduledAt = now;
        }
        clear();
        const remainingMax = maxWaitMs === undefined ? ms : Math.max(0, firstScheduledAt + maxWaitMs - now);
        timer = setTimeoutFn(() => {
          timer = null;
          firstScheduledAt = null;
          task();
        }, Math.min(ms, remainingMax));
      },
      cancel() {
        clear();
        firstScheduledAt = null;
      },
    };
  }

  function createRefreshScheduler(task, opts) {
    const {
      setTimeoutFn,
      clearTimeoutFn,
      throttleMs = THROTTLE_MS,
      nowFn = Date.now,
      isHidden = () => false,
    } = opts;
    let inFlight = false;
    let pending = false;
    let lastRunAt = -Infinity;
    let timer = null;

    function clearTimer() {
      if (timer !== null) {
        clearTimeoutFn(timer);
        timer = null;
      }
    }

    function run() {
      if (inFlight) {
        pending = true;
        return;
      }
      if (isHidden()) {
        pending = true;
        return;
      }
      clearTimer();
      inFlight = true;
      pending = false;
      lastRunAt = nowFn();
      Promise.resolve().then(task).finally(() => {
        inFlight = false;
        if (pending && !isHidden()) {
          pending = false;
          trigger();
        }
      });
    }

    function trigger() {
      if (isHidden()) {
        pending = true;
        return;
      }
      if (inFlight) {
        pending = true;
        return;
      }
      const wait = Math.max(0, lastRunAt + throttleMs - nowFn());
      if (wait === 0) {
        run();
        return;
      }
      if (timer === null) {
        timer = setTimeoutFn(() => {
          timer = null;
          run();
        }, wait);
      }
    }

    function onVisible() {
      if (!isHidden() && pending) {
        pending = false;
        trigger();
      }
    }

    function cancel() {
      clearTimer();
      pending = false;
    }

    return { trigger, onVisible, cancel };
  }

  function formatPattern(pattern, ...values) {
    let idx = 0;
    return String(pattern).replace(/%d/g, () => String(values[idx++] ?? 0));
  }

  function readDurationPatterns(doc) {
    const dataset = doc?.body?.dataset;
    if (!dataset) {
      return null;
    }
    const { durationHours, durationMinutes, durationSeconds } = dataset;
    if (!durationHours || !durationMinutes || !durationSeconds) {
      return null;
    }
    return { hours: durationHours, minutes: durationMinutes, seconds: durationSeconds };
  }

  function formatDuration(elapsedMs, patterns) {
    if (!patterns) {
      return null;
    }
    const total = Math.max(0, Math.floor(elapsedMs / 1000));
    const hours = Math.floor(total / 3600);
    const minutes = Math.floor(total / 60) % 60;
    const seconds = total % 60;
    if (hours > 0) {
      return formatPattern(patterns.hours, hours, minutes);
    }
    if (minutes > 0) {
      return formatPattern(patterns.minutes, minutes);
    }
    return formatPattern(patterns.seconds, seconds);
  }

  function tickDurations(doc, nowMs = Date.now()) {
    const patterns = readDurationPatterns(doc);
    if (!patterns || typeof doc?.querySelectorAll !== 'function') {
      return;
    }
    doc.querySelectorAll('[data-since]').forEach((el) => {
      const raw = typeof el.getAttribute === 'function' ? el.getAttribute('data-since') : el.dataset?.since;
      const since = Number(raw);
      if (!Number.isFinite(since)) {
        return;
      }
      const text = formatDuration(nowMs - since, patterns);
      if (text !== null && el.textContent !== text) {
        el.textContent = text;
      }
    });
  }

  function refreshRequest(href) {
    return [href, { credentials: 'same-origin', headers: { Accept: HTML_ACCEPT } }];
  }

  function parseHtml(parser, html) {
    return parser.parseFromString(html, 'text/html');
  }

  function openDetailsKeys(container) {
    const keys = new Set();
    if (typeof container.querySelectorAll !== 'function') {
      return keys;
    }
    container.querySelectorAll('details[data-details-key]').forEach((el) => {
      if (el.open) {
        keys.add(el.getAttribute('data-details-key'));
      }
    });
    return keys;
  }

  function restoreOpenDetails(container, keys) {
    if (keys.size === 0 || typeof container.querySelectorAll !== 'function') {
      return;
    }
    container.querySelectorAll('details[data-details-key]').forEach((el) => {
      if (keys.has(el.getAttribute('data-details-key'))) {
        el.open = true;
      }
    });
  }

  function captureScroll(container) {
    const state = {
      top: container.scrollTop ?? 0,
      left: container.scrollLeft ?? 0,
      children: new Map(),
    };
    if (typeof container.querySelectorAll === 'function') {
      container.querySelectorAll('[id], [data-scroll-key]').forEach((el) => {
        if ((el.scrollTop ?? 0) === 0 && (el.scrollLeft ?? 0) === 0) {
          return;
        }
        const key = el.id ? `#${el.id}` : `s:${el.getAttribute('data-scroll-key')}`;
        state.children.set(key, { top: el.scrollTop, left: el.scrollLeft });
      });
    }
    return state;
  }

  function restoreScroll(container, state) {
    if (state.top !== 0 || container.scrollTop !== undefined) {
      container.scrollTop = state.top;
    }
    if (state.left !== 0 || container.scrollLeft !== undefined) {
      container.scrollLeft = state.left;
    }
    if (state.children.size === 0 || typeof container.querySelectorAll !== 'function') {
      return;
    }
    container.querySelectorAll('[id], [data-scroll-key]').forEach((el) => {
      const key = el.id ? `#${el.id}` : `s:${el.getAttribute('data-scroll-key')}`;
      const saved = state.children.get(key);
      if (saved) {
        el.scrollTop = saved.top;
        el.scrollLeft = saved.left;
      }
    });
  }

  function focusKeyOf(el) {
    if (!el) return null;
    if (el.id) return { kind: 'id', value: el.id };
    const getAttr = typeof el.getAttribute === 'function' ? (k) => el.getAttribute(k) : () => null;
    const focusKey = getAttr('data-focus-key');
    if (focusKey) return { kind: 'focusKey', value: focusKey };
    const detailsKey = getAttr('data-details-key');
    if (detailsKey) return { kind: 'detailsKey', value: detailsKey };
    if (el.tagName === 'SUMMARY' && el.parentElement) {
      const parentKey = typeof el.parentElement.getAttribute === 'function'
        ? el.parentElement.getAttribute('data-details-key')
        : null;
      if (parentKey) return { kind: 'summary', value: parentKey };
    }
    const href = getAttr('href');
    if (href) return { kind: 'href', tag: el.tagName, value: href };
    const name = getAttr('name');
    if (name) return { kind: 'name', tag: el.tagName, value: name };
    return null;
  }

  function captureFocus(doc, container) {
    const active = doc?.activeElement;
    if (!active || typeof container.contains !== 'function' || !container.contains(active)) {
      return null;
    }
    const key = focusKeyOf(active);
    if (!key) return null;
    return {
      key,
      selectionStart: typeof active.selectionStart === 'number' ? active.selectionStart : null,
      selectionEnd: typeof active.selectionEnd === 'number' ? active.selectionEnd : null,
    };
  }

  function findFocusTarget(doc, container, key) {
    if (key.kind === 'id') {
      const el = doc.getElementById(key.value);
      return el && container.contains(el) ? el : null;
    }
    if (typeof container.querySelectorAll !== 'function') {
      return null;
    }
    const list = container.querySelectorAll('[data-focus-key], [data-details-key], summary, [href], [name]');
    for (const el of list) {
      const candidate = focusKeyOf(el);
      if (candidate && candidate.kind === key.kind && candidate.value === key.value && candidate.tag === key.tag) {
        return el;
      }
    }
    return null;
  }

  function restoreFocus(doc, container, saved) {
    if (!saved) return;
    const target = findFocusTarget(doc, container, saved.key);
    if (!target || typeof target.focus !== 'function') return;
    try {
      target.focus({ preventScroll: true });
    } catch {
      target.focus();
    }
    if (saved.selectionStart !== null && typeof target.setSelectionRange === 'function') {
      try {
        target.setSelectionRange(saved.selectionStart, saved.selectionEnd ?? saved.selectionStart);
      } catch {
        return;
      }
    }
  }

  function replaceLive(currentDoc, nextDoc) {
    const current = currentDoc.getElementById(LIVE_ID);
    const next = nextDoc.getElementById(LIVE_ID);
    if (!current || !next) {
      return false;
    }
    const opened = openDetailsKeys(current);
    const scroll = captureScroll(current);
    const focus = captureFocus(currentDoc, current);
    restoreOpenDetails(next, opened);
    current.replaceChildren(...Array.from(next.childNodes));
    restoreScroll(current, scroll);
    restoreFocus(currentDoc, current, focus);
    return true;
  }

  function syncIndicator(currentDoc, nextDoc) {
    const current = currentDoc.getElementById(INDICATOR_ID);
    const next = nextDoc.getElementById(INDICATOR_ID);
    if (current && next) {
      current.textContent = next.textContent;
    }
  }

  function setOffline(indicator, offline) {
    if (indicator) {
      indicator.classList.toggle(OFFLINE_CLASS, offline);
    }
  }

  async function refreshLive(env) {
    const [url, init] = refreshRequest(env.location.href);
    const response = await env.fetch(url, init);
    if (!response.ok) {
      throw new Error(`refresh failed: ${response.status}`);
    }
    if (isLoginRedirect(response)) {
      env.location.assign(LOGIN_PATH);
      throw new Error('refresh redirected to login');
    }
    const nextDoc = parseHtml(new env.DOMParser(), await response.text());
    if (!replaceLive(env.document, nextDoc)) {
      throw new Error('refresh response has no live region');
    }
    syncIndicator(env.document, nextDoc);
    tickDurations(env.document, (env.nowFn ?? Date.now)());
  }

  function isLoginRedirect(response) {
    if (response.redirected !== true || typeof response.url !== 'string') {
      return false;
    }
    try {
      return new URL(response.url).pathname === LOGIN_PATH;
    } catch {
      return false;
    }
  }

  function openStream(env) {
    if (env.stream) {
      return env.stream;
    }
    const qwStream = env.QWStream ?? root.QWStream;
    if (qwStream && typeof qwStream.shared === 'function' && !env.EventSource) {
      return qwStream.shared(env);
    }
    if (env.QWStream && typeof env.QWStream.shared === 'function') {
      return env.QWStream.shared(env);
    }
    return new env.EventSource(STREAM_URL);
  }

  function start(env) {
    const doc = env.document;
    if (!doc.getElementById(LIVE_ID)) {
      return null;
    }
    const nowFn = env.nowFn ?? Date.now;
    const indicator = () => doc.getElementById(INDICATOR_ID);
    const refresh = () => refreshLive(env).then(
      () => setOffline(indicator(), false),
      () => setOffline(indicator(), true),
    );
    const scheduler = createRefreshScheduler(refresh, {
      setTimeoutFn: env.setTimeout ?? setTimeout,
      clearTimeoutFn: env.clearTimeout ?? clearTimeout,
      throttleMs: THROTTLE_MS,
      nowFn,
      isHidden: () => Boolean(doc.hidden),
    });
    const source = openStream(env);
    let hasOpened = false;
    source.addEventListener('open', () => {
      setOffline(indicator(), false);
      if (hasOpened) {
        scheduler.trigger();
      }
      hasOpened = true;
    });
    source.addEventListener('error', () => setOffline(indicator(), true));
    REFRESH_EVENTS.forEach((type) => source.addEventListener(type, () => scheduler.trigger()));
    if (typeof doc.addEventListener === 'function') {
      doc.addEventListener('visibilitychange', () => {
        if (!doc.hidden) {
          tickDurations(doc, nowFn());
          scheduler.onVisible();
        }
      });
    }
    if (typeof env.setInterval === 'function') {
      env.setInterval(() => {
        if (!doc.hidden) {
          tickDurations(doc, nowFn());
        }
      }, TICKER_MS);
    }
    return source;
  }

  const api = {
    THROTTLE_MS,
    TICKER_MS,
    createDebouncer,
    createRefreshScheduler,
    formatDuration,
    readDurationPatterns,
    tickDurations,
    refreshRequest,
    parseHtml,
    replaceLive,
    syncIndicator,
    setOffline,
    refreshLive,
    start,
  };
  root.QWLive = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    start(root);
  }
})(globalThis);
