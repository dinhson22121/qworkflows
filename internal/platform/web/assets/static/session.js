(function (root) {
  'use strict';

  const LOGIN_PATH = '/login';
  const HIDDEN_PAUSE_MS = 5000;
  const REQUEST_TIMEOUT_MS = 15000;
  const UNAUTHORIZED = 401;

  function isLoginRedirect(response) {
    if (response?.redirected !== true || typeof response.url !== 'string') {
      return false;
    }
    try {
      return new URL(response.url).pathname === LOGIN_PATH;
    } catch {
      return false;
    }
  }

  function isSignedOut(response) {
    return response?.status === UNAUTHORIZED || isLoginRedirect(response);
  }

  function redirectIfSignedOut(response, win) {
    if (!isSignedOut(response)) {
      return false;
    }
    win.location.assign(LOGIN_PATH);
    return true;
  }

  async function probeSession(fetchFn, url, win) {
    let response;
    try {
      response = await fetchFn(url, { credentials: 'same-origin', cache: 'no-store' });
    } catch {
      return false;
    }
    return redirectIfSignedOut(response, win);
  }

  function fetchWithTimeout(fetchFn, url, init, timers = root) {
    const controller = new AbortController();
    const timer = timers.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    const request = { ...init, signal: controller.signal };
    return Promise.resolve(fetchFn(url, request)).finally(() => timers.clearTimeout(timer));
  }

  function pauseWhenHidden(env) {
    const doc = env.doc;
    if (typeof doc?.addEventListener !== 'function') {
      return () => {};
    }
    const delay = env.delay ?? HIDDEN_PAUSE_MS;
    const timers = env.timers ?? root;
    let timer = null;
    function onVisibility() {
      if (doc.hidden) {
        if (timer === null) {
          timer = timers.setTimeout(() => {
            timer = null;
            env.pause();
          }, delay);
        }
        return;
      }
      if (timer !== null) {
        timers.clearTimeout(timer);
        timer = null;
      }
      env.resume();
    }
    doc.addEventListener('visibilitychange', onVisibility);
    return () => {
      if (timer !== null) {
        timers.clearTimeout(timer);
      }
      doc.removeEventListener('visibilitychange', onVisibility);
    };
  }

  const api = {
    LOGIN_PATH,
    isLoginRedirect,
    isSignedOut,
    redirectIfSignedOut,
    probeSession,
    fetchWithTimeout,
    pauseWhenHidden,
  };
  root.QWSession = api;
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
})(globalThis);
