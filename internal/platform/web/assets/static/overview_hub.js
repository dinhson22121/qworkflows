(function (root) {
  const WORK_LINK = 'a[data-hub-work]';
  const PAT_BUTTON = '[data-hub-pat]';
  const CARD = '[data-companion-card]';
  const GESTURE_EVENT = 'qw:companion-gesture';
  const PAT_GESTURE = 'happy';

  function isModifiedClick(event) {
    return Boolean(
      event.metaKey || event.ctrlKey || event.shiftKey || event.altKey ||
      (typeof event.button === 'number' && event.button !== 0),
    );
  }

  function createHubController(env) {
    function choose(href) {
      env.history.replaceState(null, '', href);
      return Promise.resolve()
        .then(() => env.QWLive.refreshLive(env))
        .catch(() => env.location.assign(href));
    }

    function pat() {
      env.document.querySelector(CARD)?.dispatchEvent(
        new env.CustomEvent(GESTURE_EVENT, { detail: { gesture: PAT_GESTURE } }),
      );
    }

    function onClick(event) {
      if (event.target?.closest?.(PAT_BUTTON)) {
        pat();
        return null;
      }
      const link = event.target?.closest?.(WORK_LINK);
      if (!link || isModifiedClick(event) || !env.QWLive?.refreshLive) return null;
      event.preventDefault();
      return choose(link.getAttribute('href'));
    }

    function start() {
      env.document.addEventListener('click', onClick);
    }

    return { start, onClick };
  }

  const api = { createHubController };
  root.QWOverviewHub = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    createHubController(root).start();
  }
})(globalThis);
