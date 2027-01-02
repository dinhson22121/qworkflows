(function (root) {
  const STORAGE_KEY = 'qw_graph_view';
  const CHOICE_SELECTOR = '[data-graph-choice]';
  const REFRESHED_EVENT = 'qw:refreshed';
  const VIEW_EVENT = 'qw:graphview';
  const NARROW_QUERY = '(max-width: 600px)';
  const VIEWS = Object.freeze(['radar', 'tree', '3d']);

  function parseView(raw) {
    return VIEWS.includes(raw) ? raw : VIEWS[0];
  }

  function readView(win) {
    try {
      return parseView(win.localStorage.getItem(STORAGE_KEY));
    } catch {
      return VIEWS[0];
    }
  }

  function saveView(win, view) {
    try {
      win.localStorage.setItem(STORAGE_KEY, view);
    } catch {
      return false;
    }
    return true;
  }

  function isNarrow(win) {
    try {
      return Boolean(win.matchMedia?.(NARROW_QUERY)?.matches);
    } catch {
      return false;
    }
  }

  function effectiveView(win, view) {
    return view === '3d' && isNarrow(win) ? VIEWS[0] : view;
  }

  function announce(doc, view) {
    if (typeof doc.dispatchEvent !== 'function') return;
    const EventCtor = typeof CustomEvent === 'function' ? CustomEvent : null;
    if (EventCtor) doc.dispatchEvent(new EventCtor(VIEW_EVENT, { detail: { view } }));
  }

  function apply(win, doc, view) {
    const shown = effectiveView(win, view);
    doc.documentElement.setAttribute('data-graph-view', shown);
    doc.querySelectorAll(CHOICE_SELECTOR).forEach((button) => {
      button.setAttribute('aria-pressed', String(button.dataset.graphChoice === shown));
    });
    announce(doc, shown);
  }

  function bind(win) {
    const doc = win.document;
    let view = readView(win);
    const paint = () => apply(win, doc, view);
    doc.addEventListener('click', (event) => {
      const button = event.target.closest?.(CHOICE_SELECTOR);
      if (!button) return;
      view = parseView(button.dataset.graphChoice);
      saveView(win, view);
      paint();
    });
    doc.addEventListener(REFRESHED_EVENT, paint);
    try {
      const media = win.matchMedia?.(NARROW_QUERY);
      media?.addEventListener?.('change', paint);
    } catch {
      void 0;
    }
    paint();
  }

  const api = { parseView, effectiveView, bind };
  root.QWRadar = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind(root);
  }
})(globalThis);
