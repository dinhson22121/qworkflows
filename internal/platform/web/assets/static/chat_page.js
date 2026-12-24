(function (root) {
  const THREADS_ID = 'chat-threads-scroll';
  const SEARCH_ID = 'chat-search';
  const EMPTY_ID = 'chat-search-empty';
  const THREAD_SELECTOR = '.chat-thread[data-search]';
  const HIDDEN_CLASS = 'is-hidden';
  const GROUP_RECENT_ID = 'chat-group-recent';
  const CONTEXT_ID = 'chat-context';
  const AUDIT_ID = 'chat-audit';
  const SHELL_SELECTOR = '.chat-shell';
  const TOGGLE_ID = 'chat-context-toggle';
  const OPEN_CLASS = 'is-context-open';
  const REFRESH_MS = 1000;
  const REFRESH_EVENTS = ['agent_changed', 'message', 'tokens', 'leads_changed'];
  const HTML_ACCEPT = 'text/html';
  const WIDE_QUERY = '(min-width: 1100px)';
  const COMPANION_CARD_ATTR = 'data-companion-card';
  const COMPANION_SYNC_IDS = ['ws-companion-subtitle', 'ws-companion-bubble', 'ws-companion-watching'];

  function normalize(text) {
    return String(text ?? '').trim().toLowerCase();
  }

  function matchesThread(search, query) {
    const needle = normalize(query);
    return needle === '' || normalize(search).includes(needle);
  }

  function applySearch(doc, query) {
    const items = Array.from(doc.querySelectorAll(THREAD_SELECTOR));
    let visible = 0;
    items.forEach((item) => {
      const match = matchesThread(item.getAttribute('data-search'), query);
      item.classList.toggle(HIDDEN_CLASS, !match);
      if (match) visible += 1;
    });
    const empty = doc.getElementById(EMPTY_ID);
    if (empty) {
      empty.hidden = visible > 0 || items.length === 0;
    }
  }

  function replaceChildrenFrom(current, next) {
    if (!current || !next || current.isEqualNode(next)) return;
    current.replaceChildren(...Array.from(next.childNodes));
  }

  function focusHrefOf(doc) {
    const active = doc.activeElement;
    const list = doc.getElementById(GROUP_RECENT_ID);
    if (!active || !list || !list.contains(active)) return null;
    return active.getAttribute('href');
  }

  function refocus(doc, href) {
    if (!href) return;
    const list = doc.getElementById(GROUP_RECENT_ID);
    const target = Array.from(list?.querySelectorAll('a[href]') ?? []).find((a) => a.getAttribute('href') === href);
    target?.focus({ preventScroll: true });
  }

  function replaceRecent(doc, nextDoc) {
    const focused = focusHrefOf(doc);
    replaceChildrenFrom(doc.getElementById(GROUP_RECENT_ID), nextDoc.getElementById(GROUP_RECENT_ID));
    refocus(doc, focused);
  }

  function isAgentView(doc) {
    return doc.getElementById('chat-root') !== null && doc.getElementById('terminal') !== null;
  }

  function replaceContextIfAgent(doc, nextDoc) {
    if (!isAgentView(doc)) return;
    const current = doc.getElementById(CONTEXT_ID);
    const next = nextDoc.getElementById(CONTEXT_ID);
    if (current && next) {
      current.replaceChildren(...Array.from(next.childNodes));
    }
    replaceChildrenFrom(doc.getElementById(AUDIT_ID), nextDoc.getElementById(AUDIT_ID));
  }

  function createThrottle(task, win) {
    let timer = null;
    return () => {
      if (timer !== null) return;
      timer = win.setTimeout(() => {
        timer = null;
        task();
      }, REFRESH_MS);
    };
  }

  async function refreshThreads(doc, win) {
    if (doc.hidden || !win.fetch || !win.DOMParser) return;
    const response = await win.fetch(win.location.href, { credentials: 'same-origin', headers: { Accept: HTML_ACCEPT } });
    if (!response.ok) return;
    const nextDoc = new win.DOMParser().parseFromString(await response.text(), HTML_ACCEPT);
    replaceRecent(doc, nextDoc);
    replaceContextIfAgent(doc, nextDoc);
    COMPANION_SYNC_IDS.forEach((id) => replaceChildrenFrom(doc.getElementById(id), nextDoc.getElementById(id)));
  }

  // The context column is hidden below 1100px; the companion card must not mount while hidden.
  // This script runs before companion.js, so the card is detached here and mounted once the column is shown.
  function gateCompanion(doc, win) {
    const card = doc.querySelector(`[${COMPANION_CARD_ATTR}]`);
    const media = typeof win.matchMedia === 'function' ? win.matchMedia(WIDE_QUERY) : null;
    if (!card || !media || media.matches) return;
    card.removeAttribute(COMPANION_CARD_ATTR);
    media.addEventListener?.('change', () => {
      if (!media.matches || card.hasAttribute(COMPANION_CARD_ATTR)) return;
      card.setAttribute(COMPANION_CARD_ATTR, '');
      root.QWCompanion?.mountCard({
        document: doc,
        localStorage: win.localStorage,
        matchMedia: win.matchMedia.bind(win),
        addEventListener: win.addEventListener.bind(win),
        MutationObserver: win.MutationObserver,
        QWCompanion3D: win.QWCompanion3D,
      }, card);
    });
  }

  function bindRefresh(doc, win) {
    const stream = typeof win.QWStream?.shared === 'function' ? win.QWStream.shared() : null;
    if (!stream) return;
    const schedule = createThrottle(() => refreshThreads(doc, win).catch(() => {}), win);
    REFRESH_EVENTS.forEach((type) => stream.addEventListener(type, schedule));
  }

  function bindContextToggle(doc) {
    const toggle = doc.getElementById(TOGGLE_ID);
    const shell = doc.querySelector(SHELL_SELECTOR);
    if (!toggle || !shell) return;
    const setOpen = (open) => {
      shell.classList.toggle(OPEN_CLASS, open);
      toggle.setAttribute('aria-expanded', String(open));
    };
    toggle.addEventListener('click', () => setOpen(!shell.classList.contains(OPEN_CLASS)));
    doc.addEventListener('keydown', (event) => {
      if (event.key === 'Escape' && shell.classList.contains(OPEN_CLASS)) {
        setOpen(false);
        toggle.focus();
      }
    });
  }

  function bindSearch(doc) {
    const input = doc.getElementById(SEARCH_ID);
    const scroll = doc.getElementById(THREADS_ID);
    if (!input) return;
    const apply = () => applySearch(doc, input.value);
    input.addEventListener('input', apply);
    if (scroll && typeof root.MutationObserver === 'function') {
      new root.MutationObserver(apply).observe(scroll, { childList: true, subtree: true });
    }
    apply();
  }

  function boot(doc, win) {
    bindSearch(doc);
    bindContextToggle(doc);
    bindRefresh(doc, win);
    gateCompanion(doc, win);
  }

  const api = { normalize, matchesThread, applySearch, createThrottle };
  root.QWChatPage = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    boot(document, root);
  }
})(globalThis);
