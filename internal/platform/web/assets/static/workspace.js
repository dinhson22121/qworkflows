(function (root) {
  const SEARCH_ID = 'agent-search';
  const LIVE_ID = 'live';
  const ROW_SELECTOR = '.ws-agent';
  const HIDDEN_CLASS = 'is-hidden';
  const TOGGLE_ID = 'ws-filter-toggle';
  const MENU_ID = 'ws-filter-menu';
  const BADGE_ID = 'ws-filter-badge';
  const CLEAR_ID = 'ws-filter-clear';
  const SHORTCUT_ID = 'ws-shortcut';
  const COMPANION_TOGGLE_ID = 'ws-companion-toggle';
  const STAGE_SELECTOR = '.ws-stage';
  const PAUSED_CLASS = 'is-paused';
  const PAUSED_KEY = 'qw-companion-paused';
  const NEW_PARAM = 'new';
  const NEW_BUTTON_ID = 'chat-new-toggle';
  const ACTIVE_CLASS = 'is-active';
  const EMPTY_FILTER = Object.freeze({ query: '', status: '', family: '' });

  function normalize(text) {
    return String(text ?? '').trim().toLowerCase();
  }

  function matchesRow(row, filter) {
    if (filter.status && row.tone !== filter.status) {
      return false;
    }
    if (filter.family && row.family !== filter.family) {
      return false;
    }
    const needle = normalize(filter.query);
    return needle === '' || normalize(row.search).includes(needle);
  }

  function countActive(filter) {
    return [filter.query.trim() !== '', filter.status !== '', filter.family !== ''].filter(Boolean).length;
  }

  function collectRows(doc) {
    return Array.from(doc.querySelectorAll(ROW_SELECTOR), (node) => ({
      node,
      search: node.dataset.search ?? '',
      tone: node.dataset.tone ?? '',
      family: node.dataset.family ?? '',
    }));
  }

  function applyFilter(doc, filter) {
    collectRows(doc).forEach((row) => {
      row.node.classList.toggle(HIDDEN_CLASS, !matchesRow(row, filter));
    });
  }

  function isShortcut(event) {
    return Boolean((event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey && normalize(event.key) === 'k');
  }

  function shortcutLabel(platform, labels) {
    return /mac|iphone|ipad/i.test(String(platform ?? '')) ? labels.mac : labels.other;
  }

  function nextPaused(stored, reducedMotion) {
    if (stored === '1') return true;
    if (stored === '0') return false;
    return Boolean(reducedMotion);
  }

  function readFilterFromForm(doc) {
    const query = doc.getElementById(SEARCH_ID)?.value ?? '';
    const status = doc.querySelector('input[name="ws-status"]:checked')?.value ?? '';
    const family = doc.querySelector('input[name="ws-family"]:checked')?.value ?? '';
    return { query, status, family };
  }

  function bind(env) {
    const doc = env.document;
    const live = doc.getElementById(LIVE_ID);
    if (!live) {
      return null;
    }
    const state = { ...EMPTY_FILTER };
    const toggle = doc.getElementById(TOGGLE_ID);
    const menu = doc.getElementById(MENU_ID);
    const badge = doc.getElementById(BADGE_ID);
    const apply = () => {
      applyFilter(doc, state);
      const active = countActive(state);
      toggle?.classList.toggle(ACTIVE_CLASS, active > 0);
      if (badge) {
        badge.hidden = active === 0;
        badge.textContent = String(active);
      }
    };
    const setMenu = (open) => {
      if (!menu || !toggle) return;
      menu.hidden = !open;
      toggle.setAttribute('aria-expanded', String(open));
    };
    const input = doc.getElementById(SEARCH_ID);
    input?.addEventListener('input', () => {
      state.query = input.value;
      apply();
    });
    doc.querySelectorAll('input[name="ws-status"], input[name="ws-family"]').forEach((radio) => {
      radio.addEventListener('change', () => {
        Object.assign(state, readFilterFromForm(doc), { query: state.query });
        apply();
      });
    });
    toggle?.addEventListener('click', () => setMenu(menu?.hidden ?? false));
    doc.getElementById(CLEAR_ID)?.addEventListener('click', () => {
      Object.assign(state, EMPTY_FILTER);
      if (input) input.value = '';
      doc.querySelectorAll('input[name="ws-status"], input[name="ws-family"]').forEach((radio) => {
        radio.checked = radio.value === '';
      });
      apply();
    });
    doc.addEventListener('keydown', (event) => {
      if (event.key === 'Escape' && menu && !menu.hidden) {
        setMenu(false);
        toggle?.focus();
        return;
      }
      if (!isShortcut(event)) return;
      event.preventDefault();
      setMenu(true);
      input?.focus();
      input?.select();
    });
    doc.addEventListener('click', (event) => {
      if (menu && !menu.hidden && !menu.contains(event.target) && event.target !== toggle) {
        setMenu(false);
      }
    });
    const kbd = doc.getElementById(SHORTCUT_ID);
    if (kbd) {
      kbd.textContent = shortcutLabel(env.navigator?.platform, { mac: kbd.dataset.labelMac, other: kbd.dataset.labelOther });
    }
    bindCompanion(env, doc);
    bindNewLeadParam(env, doc);
    const observer = new env.MutationObserver(apply);
    observer.observe(live, { childList: true, subtree: true });
    apply();
    return observer;
  }

  function bindCompanion(env, doc) {
    const toggle = doc.getElementById(COMPANION_TOGGLE_ID);
    const stage = toggle?.closest(STAGE_SELECTOR);
    if (!toggle || !stage) return;
    const storage = env.localStorage;
    const reduced = env.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    const render = (paused) => {
      stage.classList.toggle(PAUSED_CLASS, paused);
      toggle.setAttribute('aria-pressed', String(paused));
      toggle.setAttribute('aria-label', paused ? toggle.dataset.labelPlay : toggle.dataset.labelPause);
    };
    render(nextPaused(storage?.getItem(PAUSED_KEY) ?? null, reduced));
    toggle.addEventListener('click', () => {
      const paused = !stage.classList.contains(PAUSED_CLASS);
      storage?.setItem(PAUSED_KEY, paused ? '1' : '0');
      render(paused);
    });
  }

  function bindNewLeadParam(env, doc) {
    const params = new URLSearchParams(env.location?.search ?? '');
    if (params.get(NEW_PARAM) !== '1') return;
    doc.getElementById(NEW_BUTTON_ID)?.click();
  }

  const api = { normalize, matchesRow, countActive, collectRows, applyFilter, isShortcut, shortcutLabel, nextPaused, readFilterFromForm, bind };
  root.QWWorkspace = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind({
      document,
      MutationObserver: root.MutationObserver,
      localStorage: root.localStorage,
      matchMedia: root.matchMedia?.bind(root),
      navigator: root.navigator,
      location: root.location,
    });
  }
})(globalThis);
