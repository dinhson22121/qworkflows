(function (root) {
  const DEBOUNCE_MS = 1500;
  const MAX_WAIT_MS = 5000;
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

  function replaceLive(currentDoc, nextDoc) {
    const current = currentDoc.getElementById(LIVE_ID);
    const next = nextDoc.getElementById(LIVE_ID);
    if (!current || !next) {
      return false;
    }
    const opened = openDetailsKeys(current);
    restoreOpenDetails(next, opened);
    current.replaceChildren(...Array.from(next.childNodes));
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
  }

  function isLoginRedirect(response) {
    if (response.redirected !== true || typeof response.url !== 'string') {
      return false;
    }
    try {
      return new URL(response.url).pathname === LOGIN_PATH;
    } catch (error) {
      return false;
    }
  }

  function start(env) {
    const doc = env.document;
    if (!doc.getElementById(LIVE_ID)) {
      return null;
    }
    const indicator = () => doc.getElementById(INDICATOR_ID);
    const debouncer = createDebouncer(env.setTimeout, env.clearTimeout, DEBOUNCE_MS, MAX_WAIT_MS);
    const refresh = () => refreshLive(env).then(
      () => setOffline(indicator(), false),
      () => setOffline(indicator(), true),
    );
    const source = new env.EventSource(STREAM_URL);
    let hasOpened = false;
    source.addEventListener('open', () => {
      setOffline(indicator(), false);
      if (hasOpened) {
        refresh();
      }
      hasOpened = true;
    });
    source.addEventListener('error', () => setOffline(indicator(), true));
    REFRESH_EVENTS.forEach((type) => source.addEventListener(type, () => debouncer.schedule(refresh)));
    return source;
  }

  const api = {
    createDebouncer,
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
