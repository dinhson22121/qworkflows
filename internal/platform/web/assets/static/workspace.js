(function (root) {
  const SEARCH_ID = 'agent-search';
  const LIVE_ID = 'live';
  const REFRESHED_EVENT = 'qw:refreshed';
  const ROW_SELECTOR = 'a[data-search]';
  const PANEL_ID = 'ws-panel';
  const NEW_LEAD_PARAM = 'new';
  const TAB_KEY = 'qw_ws_tab';
  const TABS = Object.freeze(['chat', 'console', 'activity', 'pane']);
  const TAB_CHANGE_EVENT = 'qw:tabchange';
  const TABS_EVENT = 'qw:tabsavailable';
  const ADDRESS_PARAMS = Object.freeze(['lead', 'agent', 'new']);
  const HIDDEN_CLASS = 'is-hidden';
  const TOGGLE_ID = 'ws-filter-toggle';
  const MENU_ID = 'ws-filter-menu';
  const BADGE_ID = 'ws-filter-badge';
  const CLEAR_ID = 'ws-filter-clear';
  const SHORTCUT_ID = 'ws-shortcut';
  const ACTIVE_CLASS = 'is-active';
  const EMPTY_FILTER = Object.freeze({ query: '', status: '', family: '' });
  const WAVE_SITUATIONS = Object.freeze(['waiting', 'finished']);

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

  function stored(env, area, key) {
    try {
      return env[area]?.getItem(key) ?? null;
    } catch {
      return null;
    }
  }

  function store(env, area, key, value) {
    try {
      env[area]?.setItem(key, value);
    } catch {
      return;
    }
  }

  function isChoiceAvailable(doc, attribute, value) {
    const btn = doc.querySelector?.(`[role="tab"][data-${attribute}-choice="${value}"]`);
    return !btn || !btn.hidden;
  }

  function bindChoice(env, options) {
    const { doc, hostId, attribute, choices, area, key, pressed } = options;
    const host = doc.getElementById(hostId);
    if (!host) return;
    let current = stored(env, area, key);
    if (!choices.includes(current)) current = choices[0];
    const paint = () => {
      const shown = isChoiceAvailable(doc, attribute, current) ? current : choices[0];
      host.setAttribute(`data-${attribute}`, shown);
      doc.querySelectorAll(`[data-${attribute}-choice]`).forEach((button) => {
        if (button.hasAttribute(pressed)) button.setAttribute(pressed, String(button.getAttribute(`data-${attribute}-choice`) === shown));
      });
    };
    const choose = (value) => {
      if (!choices.includes(value) || !isChoiceAvailable(doc, attribute, value)) return;
      current = value;
      store(env, area, key, current);
      paint();
      if (typeof doc.dispatchEvent === 'function' && typeof CustomEvent === 'function') {
        doc.dispatchEvent(new CustomEvent(TAB_CHANGE_EVENT, { detail: { tab: current } }));
      }
    };
    doc.addEventListener('click', (event) => {
      const chosen = event.target.closest?.(`[data-${attribute}-choice]`)?.getAttribute(`data-${attribute}-choice`);
      choose(chosen);
    });
    doc.addEventListener('keydown', (event) => {
      const tab = event.target.closest?.(`[role="tab"][data-${attribute}-choice]`);
      if (!tab) return;
      const visible = Array.from(doc.querySelectorAll(`[role="tab"][data-${attribute}-choice]`)).filter((el) => !el.hidden);
      const idx = visible.indexOf(tab);
      if (idx < 0) return;
      let next = -1;
      if (event.key === 'ArrowRight') next = (idx + 1) % visible.length;
      else if (event.key === 'ArrowLeft') next = (idx - 1 + visible.length) % visible.length;
      else if (event.key === 'Home') next = 0;
      else if (event.key === 'End') next = visible.length - 1;
      if (next < 0) return;
      event.preventDefault();
      visible[next].focus();
      choose(visible[next].getAttribute(`data-${attribute}-choice`));
    });
    doc.addEventListener(REFRESHED_EVENT, paint);
    doc.addEventListener(TABS_EVENT, paint);
    paint();
  }

  function keepAddress(env, doc) {
    const address = doc.getElementById(PANEL_ID)?.dataset?.address;
    const params = new URLSearchParams(env.location?.search ?? '');
    if (!address || ADDRESS_PARAMS.some((name) => params.has(name))) return;
    env.history?.replaceState(env.history.state, '', address);
  }

  function markSelected(doc) {
    const chosen = doc.getElementById(PANEL_ID)?.dataset?.agentId;
    doc.querySelectorAll('a[data-agent-id]').forEach((link) => {
      if (chosen && link.getAttribute('data-agent-id') === chosen) link.setAttribute('aria-current', 'true');
      else link.removeAttribute('aria-current');
    });
  }

  function bindSelection(doc) {
    doc.addEventListener(REFRESHED_EVENT, () => markSelected(doc));
    markSelected(doc);
  }

  function bindPanel(env, doc) {
    keepAddress(env, doc);
    bindSelection(doc);
    if (new URLSearchParams(env.location?.search ?? '').has(NEW_LEAD_PARAM)) store(env, 'sessionStorage', TAB_KEY, TABS[0]);
    bindChoice(env, { doc, hostId: PANEL_ID, attribute: 'tab', choices: TABS, area: 'sessionStorage', key: TAB_KEY, pressed: 'aria-selected' });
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
      if (menu && !menu.hidden && !menu.contains(event.target) && !toggle?.contains(event.target)) {
        setMenu(false);
      }
    });
    const kbd = doc.getElementById(SHORTCUT_ID);
    if (kbd) {
      kbd.textContent = shortcutLabel(env.navigator?.platform, { mac: kbd.dataset.labelMac, other: kbd.dataset.labelOther });
    }
    bindPanel(env, doc);
    doc.addEventListener(REFRESHED_EVENT, apply);
    apply();
    return live;
  }

  function nextWave(previous, current) {
    return current !== previous && WAVE_SITUATIONS.includes(current);
  }

  const api = { normalize, matchesRow, countActive, collectRows, applyFilter, isShortcut, shortcutLabel, nextPaused, nextWave, readFilterFromForm, bind };
  root.QWWorkspace = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind({
      document,
      matchMedia: root.matchMedia?.bind(root),
      navigator: root.navigator,
      location: root.location,
      history: root.history,
      get localStorage() {
        return root.localStorage;
      },
      get sessionStorage() {
        return root.sessionStorage;
      },
    });
  }
})(globalThis);
