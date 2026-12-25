(function (root) {
  const STORAGE_KEY = 'qw_graph_view';
  const CHOICE_SELECTOR = '[data-graph-choice]';
  const REFRESHED_EVENT = 'qw:refreshed';
  const VIEWS = Object.freeze(['radar', 'tree']);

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

  function apply(doc, view) {
    doc.documentElement.setAttribute('data-graph-view', view);
    doc.querySelectorAll(CHOICE_SELECTOR).forEach((button) => {
      button.setAttribute('aria-pressed', String(button.dataset.graphChoice === view));
    });
  }

  function bind(win) {
    const doc = win.document;
    let view = readView(win);
    doc.addEventListener('click', (event) => {
      const button = event.target.closest?.(CHOICE_SELECTOR);
      if (!button) return;
      view = parseView(button.dataset.graphChoice);
      saveView(win, view);
      apply(doc, view);
    });
    doc.addEventListener(REFRESHED_EVENT, () => apply(doc, view));
    apply(doc, view);
  }

  const api = { parseView, bind };
  root.QWRadar = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind(root);
  }
})(globalThis);
