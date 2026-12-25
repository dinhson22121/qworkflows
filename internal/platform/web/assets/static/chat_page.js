(function (root) {
  const REFRESHED_EVENT = 'qw:refreshed';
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
    const changed = root.QWChat.replaceKeepingDetails(doc.getElementById(GROUP_RECENT_ID), nextDoc.getElementById(GROUP_RECENT_ID));
    refocus(doc, focused);
    return changed;
  }

  function isAgentView(doc) {
    return doc.getElementById('chat-root') !== null && doc.getElementById('terminal') !== null;
  }

  function replaceContextIfAgent(doc, nextDoc) {
    if (!isAgentView(doc)) return false;
    const current = doc.getElementById(CONTEXT_ID);
    const next = nextDoc.getElementById(CONTEXT_ID);
    const changes = [
      root.QWChat.replaceKeepingDetails(current, next),
      root.QWChat.replaceKeepingDetails(doc.getElementById(AUDIT_ID), nextDoc.getElementById(AUDIT_ID)),
    ];
    return changes.includes(true);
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
    if (!win.fetch || !win.DOMParser) return;
    const response = await win.fetch(win.location.href, {
      credentials: 'same-origin',
      headers: { Accept: HTML_ACCEPT },
      signal: AbortSignal.timeout(root.QWChat.REFRESH_TIMEOUT_MS),
    });
    if (root.QWSession.redirectIfSignedOut(response, win) || !response.ok) return;
    const nextDoc = new win.DOMParser().parseFromString(await response.text(), HTML_ACCEPT);
    if (root.QWPatch.reloadWhenRestyled(doc, nextDoc, win)) return;
    const changes = [
      replaceRecent(doc, nextDoc),
      replaceContextIfAgent(doc, nextDoc),
      ...COMPANION_SYNC_IDS.map((id) => root.QWChat.replaceKeepingDetails(doc.getElementById(id), nextDoc.getElementById(id))),
    ];
    if (changes.includes(true)) {
      root.QWPatch.announceRefresh(doc, win.CustomEvent);
    }
  }

  function mountCompanion(doc, win, card) {
    if (card.hasAttribute(COMPANION_CARD_ATTR)) return;
    card.setAttribute(COMPANION_CARD_ATTR, '');
    root.QWCompanion?.mountCard({
      document: doc,
      get localStorage() {
        return win.localStorage;
      },
      matchMedia: win.matchMedia.bind(win),
      addEventListener: win.addEventListener.bind(win),
      QWCompanion3D: win.QWCompanion3D,
    }, card);
  }

  function gateCompanion(doc, win) {
    const card = doc.querySelector(`[${COMPANION_CARD_ATTR}]`);
    const media = typeof win.matchMedia === 'function' ? win.matchMedia(WIDE_QUERY) : null;
    if (!card || !media || media.matches) return () => {};
    card.removeAttribute(COMPANION_CARD_ATTR);
    const mount = () => mountCompanion(doc, win, card);
    media.addEventListener?.('change', () => {
      if (media.matches) mount();
    });
    return mount;
  }

  function bindRefresh(doc, win) {
    const stream = typeof win.QWStream?.shared === 'function' ? win.QWStream.shared() : null;
    if (!stream) return;
    let missed = false;
    const gated = root.QWChat.createRequestGate(() => {
      missed = doc.hidden === true;
      return missed ? undefined : refreshThreads(doc, win);
    });
    doc.addEventListener?.('visibilitychange', () => {
      if (!doc.hidden && missed) gated();
    });
    const schedule = createThrottle(gated, win);
    REFRESH_EVENTS.forEach((type) => stream.addEventListener(type, schedule));
  }

  function bindContextToggle(doc, onOpen) {
    const toggle = doc.getElementById(TOGGLE_ID);
    const shell = doc.querySelector(SHELL_SELECTOR);
    if (!toggle || !shell) return;
    const setOpen = (open) => {
      shell.classList.toggle(OPEN_CLASS, open);
      toggle.setAttribute('aria-expanded', String(open));
      if (open) onOpen();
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
    if (!input) return;
    const apply = () => applySearch(doc, input.value);
    input.addEventListener('input', apply);
    doc.addEventListener(REFRESHED_EVENT, apply);
    apply();
  }

  function boot(doc, win) {
    bindSearch(doc);
    bindContextToggle(doc, gateCompanion(doc, win));
    bindRefresh(doc, win);
  }

  const api = { normalize, matchesThread, applySearch, createThrottle, gateCompanion, bindContextToggle, bindRefresh };
  root.QWChatPage = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    boot(document, root);
  }
})(globalThis);
