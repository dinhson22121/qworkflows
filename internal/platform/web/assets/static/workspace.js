(function (root) {
  const SEARCH_ID = 'agent-search';
  const LIVE_ID = 'live';
  const ROW_SELECTOR = '.ws-agent-row';
  const SEARCH_ATTRIBUTE = 'search';
  const HIDDEN_CLASS = 'is-hidden';

  function normalize(text) {
    return String(text ?? '').trim().toLowerCase();
  }

  function filterRows(rows, query) {
    const needle = normalize(query);
    return rows.map((row) => ({
      ...row,
      visible: needle === '' || normalize(row.search).includes(needle),
    }));
  }

  function collectRows(doc) {
    return Array.from(doc.querySelectorAll(ROW_SELECTOR), (node) => ({
      node,
      search: node.dataset[SEARCH_ATTRIBUTE] ?? '',
    }));
  }

  function applyFilter(doc, query) {
    filterRows(collectRows(doc), query).forEach(({ node, visible }) => {
      node.classList.toggle(HIDDEN_CLASS, !visible);
    });
  }

  function bind(env) {
    const doc = env.document;
    const input = doc.getElementById(SEARCH_ID);
    const live = doc.getElementById(LIVE_ID);
    if (!input || !live) {
      return null;
    }
    const apply = () => applyFilter(doc, input.value);
    input.addEventListener('input', apply);
    const observer = new env.MutationObserver(apply);
    observer.observe(live, { childList: true, subtree: true });
    apply();
    return observer;
  }

  const api = { normalize, filterRows, collectRows, applyFilter, bind };
  root.QWWorkspace = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind({ document, MutationObserver: root.MutationObserver });
  }
})(globalThis);
