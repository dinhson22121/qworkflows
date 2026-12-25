(function (root) {
  const DAY_LINK = 'a[data-usage-day]';
  const CHOSEN = 'a.usage-day.is-chosen';
  const LEDGER = '.usage-days';
  const DETAIL_ID = 'usage-day';
  const NARROW = '(max-width: 1024px)';
  const REDUCED = '(prefers-reduced-motion: reduce)';
  const DATE_CHECK_MS = 60000;

  function isModifiedClick(event) {
    return Boolean(
      event.metaKey || event.ctrlKey || event.shiftKey || event.altKey ||
      (typeof event.button === 'number' && event.button !== 0),
    );
  }

  function createUsageController(env) {
    const doc = env.document;
    const matches = (query) => env.matchMedia?.(query).matches ?? false;

    function keepChosenInView() {
      const box = doc.querySelector(LEDGER);
      const row = box?.querySelector(CHOSEN);
      if (!row) return;
      const outer = box.getBoundingClientRect();
      const inner = row.getBoundingClientRect();
      if (inner.top < outer.top) box.scrollTop += inner.top - outer.top;
      else if (inner.bottom > outer.bottom) box.scrollTop += inner.bottom - outer.bottom;
    }

    function revealDetail() {
      if (!matches(NARROW)) return;
      doc.getElementById(DETAIL_ID)?.scrollIntoView({
        block: 'start',
        behavior: matches(REDUCED) ? 'auto' : 'smooth',
      });
    }

    function refresh() {
      return Promise.resolve().then(() => env.QWLive.refreshLive(env));
    }

    function choose(href) {
      env.history.pushState(null, '', href);
      return refresh().then(revealDetail, () => env.location.assign(href));
    }

    function watchDate() {
      const today = () => (env.now?.() ?? new Date()).toDateString();
      let shown = today();
      env.setInterval?.(() => {
        if (today() === shown) return null;
        shown = today();
        return refresh().catch(() => { shown = ''; });
      }, DATE_CHECK_MS);
    }

    function onClick(event) {
      const link = event.target?.closest?.(DAY_LINK);
      if (!link || isModifiedClick(event) || !env.history?.pushState || !env.QWLive?.refreshLive) return null;
      event.preventDefault();
      return choose(link.getAttribute('href').split('#')[0]);
    }

    function onPopState() {
      return refresh().then(keepChosenInView, () => env.location.reload());
    }

    function start() {
      doc.addEventListener('click', onClick);
      env.addEventListener?.('popstate', onPopState);
      keepChosenInView();
      watchDate();
    }

    return { start, onClick, onPopState, keepChosenInView };
  }

  const api = { createUsageController };
  root.QWUsage = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    createUsageController(root).start();
  }
})(globalThis);
