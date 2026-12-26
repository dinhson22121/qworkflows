(function (root) {
  const session = root.QWSession ?? (typeof require === 'function' ? require('./session.js') : null);
  const THROTTLE_MS = 1000;
  const TICKER_MS = 1000;
  const REFRESH_TIMEOUT_MS = 10000;
  const STREAM_URL = '/api/events';
  const LIVE_ID = 'live';
  const INDICATOR_ID = 'live-indicator';
  const SYNCED_REGION_IDS = ['ws-head-live', 'ov-head-totals', 'ov-insight', 'ws-companion-subtitle', 'ws-companion-bubble', 'ws-companion-watching', 'ws-panel-status', 'ws-panel-running', 'ws-panel-count', 'ws-panel-console', 'ws-panel-activity', 'ws-panel-delegated', 'ws-panel-last'];
  const OFFLINE_CLASS = 'is-offline';
  const HTML_ACCEPT = 'text/html';
  const REFRESH_EVENTS = ['agent_changed', 'message', 'tokens', 'leads_changed'];
  const patch = root.QWPatch ?? (typeof require === 'function' ? require('./patch.js') : null);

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
    return [href, {
      credentials: 'same-origin',
      headers: { Accept: HTML_ACCEPT },
      signal: AbortSignal.timeout(REFRESH_TIMEOUT_MS),
    }];
  }

  function parseHtml(parser, html) {
    return parser.parseFromString(html, 'text/html');
  }

  function captureFocus(doc, container) {
    const active = doc?.activeElement;
    if (!active || typeof container.contains !== 'function' || !container.contains(active)) {
      return null;
    }
    return {
      node: active,
      selectionStart: typeof active.selectionStart === 'number' ? active.selectionStart : null,
      selectionEnd: typeof active.selectionEnd === 'number' ? active.selectionEnd : null,
    };
  }

  function restoreFocus(doc, saved) {
    if (!saved || doc.activeElement === saved.node || !saved.node.isConnected) return;
    saved.node.focus({ preventScroll: true });
    if (saved.selectionStart !== null && typeof saved.node.setSelectionRange === 'function') {
      saved.node.setSelectionRange(saved.selectionStart, saved.selectionEnd ?? saved.selectionStart);
    }
  }

  function replaceLive(currentDoc, nextDoc) {
    const current = currentDoc.getElementById(LIVE_ID);
    const next = nextDoc.getElementById(LIVE_ID);
    if (!current || !next) {
      return false;
    }
    const focus = captureFocus(currentDoc, current);
    const attributes = current.attributes ? patch.syncAttributes(current, next) : 0;
    const operations = attributes + patch.patchChildren(current, next);
    restoreFocus(currentDoc, focus);
    return operations > 0;
  }

  function syncIndicator(currentDoc, nextDoc) {
    const current = currentDoc.getElementById(INDICATOR_ID);
    const next = nextDoc.getElementById(INDICATOR_ID);
    if (!current || !next || current.textContent === next.textContent) {
      return false;
    }
    current.textContent = next.textContent;
    return true;
  }

  function syncRegion(currentDoc, nextDoc, id) {
    const current = currentDoc.getElementById(id);
    const next = nextDoc.getElementById(id);
    return Boolean(current && next) && patch.patchChildren(current, next) > 0;
  }

  function syncRegions(currentDoc, nextDoc) {
    return SYNCED_REGION_IDS.map((id) => syncRegion(currentDoc, nextDoc, id)).includes(true);
  }

  function setOffline(indicator, offline) {
    if (indicator) {
      indicator.classList.toggle(OFFLINE_CLASS, offline);
    }
  }

  let latestRefresh = 0;

  async function refreshLive(env) {
    const seq = ++latestRefresh;
    const isCurrent = () => seq === latestRefresh;
    try {
      return await applyRefresh(env, isCurrent);
    } catch (error) {
      if (!isCurrent()) {
        return false;
      }
      throw error;
    }
  }

  async function applyRefresh(env, isCurrent) {
    const [url, init] = refreshRequest(env.location.href);
    const response = await env.fetch(url, init);
    if (!response.ok) {
      throw new Error(`refresh failed: ${response.status}`);
    }
    if (session.redirectIfSignedOut(response, env)) {
      throw new Error('refresh redirected to login');
    }
    const nextDoc = parseHtml(new env.DOMParser(), await response.text());
    if (!nextDoc.getElementById(LIVE_ID)) {
      throw new Error('refresh response has no live region');
    }
    if (!isCurrent()) {
      return false;
    }
    if (patch.reloadWhenRestyled(env.document, nextDoc, env)) {
      return true;
    }
    const changed = [
      replaceLive(env.document, nextDoc),
      syncIndicator(env.document, nextDoc),
      syncRegions(env.document, nextDoc),
    ].includes(true);
    if (changed) {
      patch.announceRefresh(env.document, env.CustomEvent);
    }
    tickDurations(env.document, (env.nowFn ?? Date.now)());
    return true;
  }


  function openStream(env) {
    if (env.stream) {
      return env.stream;
    }
    if (typeof env.QWStream?.shared === 'function') {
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
      (applied) => {
        if (applied) {
          setOffline(indicator(), false);
        }
      },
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
    source.addEventListener('error', () => {
      setOffline(indicator(), true);
    });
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
    createRefreshScheduler,
    formatDuration,
    readDurationPatterns,
    tickDurations,
    refreshRequest,
    parseHtml,
    replaceLive,
    syncIndicator,
    syncRegions,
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
