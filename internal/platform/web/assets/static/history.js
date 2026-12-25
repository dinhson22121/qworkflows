(function (root) {
  const LIVE_ID = 'live';
  const REFRESHED_EVENT = 'qw:refreshed';
  const FORM_ID = 'hist-filter-form';
  const COPIED_RESET_MS = 1800;
  const INDICATOR_ID = 'live-indicator';
  const LOADING_DELAY_MS = 150;
  const MAX_OPEN_GROUPS = 50;
  const IME_KEY_CODE = 229;
  const TYPING_KEYS = /^(\d|ArrowUp|ArrowDown|Backspace|Delete)$/;

  function isModifiedClick(event) {
    return Boolean(
      event.metaKey || event.ctrlKey || event.shiftKey || event.altKey ||
      (typeof event.button === 'number' && event.button !== 0),
    );
  }

  function isTextInput(el) {
    if (!el) return false;
    const tag = el.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable === true;
  }

  function createHistoryController(env) {
    const doc = env.document;
    const expanded = new Set();
    const collapsed = new Set();

    const waiting = new Map();
    let loading = null;

    function liveContainer() {
      return doc.getElementById(LIVE_ID) || doc;
    }

    function applyGroupState(container) {
      if (!container || typeof container.querySelectorAll !== 'function') {
        return;
      }
      container.querySelectorAll('[data-group-toggle]').forEach((btn) => {
        const id = btn.getAttribute('data-group-toggle');
        if (!id) return;
        let isOpen = btn.getAttribute('aria-expanded') === 'true';
        if (expanded.has(id)) isOpen = true;
        if (collapsed.has(id)) isOpen = false;
        setGroupOpen(container, btn, id, isOpen);
      });
    }

    function groupRows(container, id) {
      return Array.from(container.querySelectorAll('[data-parent-group]'))
        .filter((row) => row.getAttribute('data-parent-group') === id);
    }

    function findToggle(id) {
      return Array.from(liveContainer().querySelectorAll('[data-group-toggle]'))
        .find((btn) => btn.getAttribute('data-group-toggle') === id);
    }

    function setGroupOpen(container, btn, id, isOpen) {
      btn.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
      groupRows(container, id).forEach((row) => {
        row.hidden = !isOpen;
      });
    }

    function canLoadInPlace() {
      return Boolean(env.location?.href && env.history?.replaceState && env.QWLive?.refreshLive);
    }

    function openGroupsHref(href) {
      if (!canLoadInPlace()) return href;
      const url = new URL(href, env.location.href);
      const current = new URL(env.location.href).searchParams.getAll('open');
      const kept = new Set([...current, ...url.searchParams.getAll('open')]
        .filter((id) => !expanded.has(id) && !collapsed.has(id)));
      url.searchParams.delete('open');
      [...kept, ...expanded].slice(-MAX_OPEN_GROUPS).forEach((id) => url.searchParams.append('open', id));
      return url.pathname + url.search;
    }

    function syncOpenParams() {
      if (!canLoadInPlace()) return;
      const url = new URL(env.location.href);
      const next = openGroupsHref(url.href);
      if (next !== url.pathname + url.search) {
        env.history.replaceState(env.history.state, '', next);
      }
    }

    function rememberOpen(id, isOpen) {
      expanded.delete(id);
      collapsed.delete(id);
      (isOpen ? expanded : collapsed).add(id);
      if (expanded.size > MAX_OPEN_GROUPS) {
        expanded.delete(expanded.values().next().value);
      }
    }

    function stopWaiting(id) {
      if (!waiting.has(id)) return;
      (env.clearTimeout ?? clearTimeout)(waiting.get(id));
      waiting.delete(id);
      findToggle(id)?.removeAttribute('aria-busy');
    }

    function setLoadFailed(failed) {
      env.QWLive?.setOffline?.(doc.getElementById(INDICATOR_ID), failed);
    }

    function failGroups(ids) {
      const container = liveContainer();
      const missing = ids.filter((id) => waiting.has(id) && groupRows(container, id).length === 0);
      ids.forEach(stopWaiting);
      missing.forEach((id) => {
        rememberOpen(id, false);
        const btn = findToggle(id);
        if (btn) setGroupOpen(container, btn, id, false);
      });
      syncOpenParams();
      if (missing.length > 0) setLoadFailed(true);
    }

    function settleGroups(ids) {
      const container = liveContainer();
      Array.from(waiting.keys())
        .filter((id) => ids.includes(id) || groupRows(container, id).length > 0)
        .forEach(stopWaiting);
    }

    async function loadWaiting() {
      while (waiting.size > 0) {
        const asked = Array.from(waiting.keys());
        try {
          const applied = await refreshLiveInPlace();
          if (applied !== false) setLoadFailed(false);
          settleGroups(applied === false ? [] : asked);
        } catch {
          failGroups(asked);
        }
      }
      loading = null;
    }

    function loadGroup(id) {
      stopWaiting(id);
      const showBusy = () => findToggle(id)?.setAttribute('aria-busy', 'true');
      waiting.set(id, (env.setTimeout ?? setTimeout)(showBusy, LOADING_DELAY_MS));
      loading ??= loadWaiting();
    }

    function canToggle(btn) {
      return canLoadInPlace() || groupRows(liveContainer(), btn.getAttribute('data-group-toggle')).length > 0;
    }

    function toggleGroup(btn) {
      const id = btn.getAttribute('data-group-toggle');
      if (!id) return;
      const container = liveContainer();
      const nextOpen = btn.getAttribute('aria-expanded') !== 'true';
      rememberOpen(id, nextOpen);
      setGroupOpen(container, btn, id, nextOpen);
      syncOpenParams();
      if (!nextOpen) {
        stopWaiting(id);
      } else if (canLoadInPlace() && groupRows(container, id).length === 0) {
        loadGroup(id);
      }
    }

    function handleCopy(btn) {
      const id = btn.getAttribute('data-copy-id');
      if (!id) return;
      const original = btn.dataset.originalLabel || btn.textContent;
      btn.dataset.originalLabel = original;
      const copiedLabel = btn.getAttribute('data-copied-label');
      const clipboard = env.navigator?.clipboard;
      const finish = () => {
        if (!copiedLabel) return;
        btn.textContent = copiedLabel;
        (env.setTimeout ?? setTimeout)(() => {
          btn.textContent = original;
        }, COPIED_RESET_MS);
      };
      if (clipboard && typeof clipboard.writeText === 'function') {
        Promise.resolve(clipboard.writeText(id)).then(finish, () => {});
      }
    }

    function refreshLiveInPlace() {
      if (typeof env.QWLive?.refreshLive === 'function') {
        return Promise.resolve(env.QWLive.refreshLive(env));
      }
      return Promise.reject(new Error('live refresh unavailable'));
    }

    let returnKey = null;

    function rememberSelection() {
      const row = doc.querySelector?.('tr.is-selected a.hist-row-link');
      returnKey = row?.getAttribute('data-focus-key') ?? returnKey;
    }

    function returnFocus() {
      if (returnKey === null || doc.querySelector('.hist-inspector')) return;
      const key = returnKey;
      returnKey = null;
      const row = Array.from(doc.querySelectorAll('[data-focus-key]'))
        .find((el) => el.getAttribute('data-focus-key') === key);
      if (doc.activeElement && doc.activeElement !== doc.body) return;
      const usable = row && !row.closest('tr')?.hidden;
      (usable ? row : doc.querySelector('.hist-search-input'))?.focus({ preventScroll: true });
    }

    function closeInspector(href) {
      rememberSelection();
      selectInPlace(href);
    }

    function selectInPlace(target) {
      if (!target) return;
      const href = openGroupsHref(target);
      if (env.history && typeof env.history.pushState === 'function' && typeof env.QWLive?.refreshLive === 'function') {
        env.history.pushState(null, '', href);
        refreshLiveInPlace().catch(() => {
          if (env.location && typeof env.location.assign === 'function') {
            env.location.assign(href);
          }
        });
        return;
      }
      if (env.location && typeof env.location.assign === 'function') {
        env.location.assign(href);
      }
    }

    function onClick(event) {
      const target = event.target;
      if (!target || typeof target.closest !== 'function') return;

      const toggleBtn = target.closest('[data-group-toggle]');
      if (toggleBtn) {
        if (isModifiedClick(event) || !canToggle(toggleBtn)) return;
        event.preventDefault();
        toggleGroup(toggleBtn);
        return;
      }

      const copyBtn = target.closest('[data-copy-id]');
      if (copyBtn) {
        event.preventDefault();
        handleCopy(copyBtn);
        return;
      }

      const backdrop = target.closest('[data-inspector-close]');
      if (backdrop) {
        event.preventDefault();
        closeInspector(backdrop.getAttribute('data-inspector-close'));
        return;
      }

      const inPlaceLink = target.closest('a.hist-row-link, a.hist-agent-select, a.hist-inspector-close');
      if (inPlaceLink) {
        if (isModifiedClick(event)) return;
        const href = inPlaceLink.getAttribute('href');
        if (href) {
          event.preventDefault();
          const closing = target.closest('a.hist-inspector-close');
          (closing ? closeInspector : selectInPlace)(href);
        }
        return;
      }

      if (target.closest('a, button, input, select')) {
        return;
      }
      if (isModifiedClick(event)) return;
      const row = target.closest('tr[data-group-id], tr[data-parent-group]');
      selectInPlace(row?.querySelector('a.hist-row-link')?.getAttribute('href'));
    }

    function onKeyDown(event) {
      if (event.key === 'Enter' && (event.isComposing || event.keyCode === IME_KEY_CODE)) {
        event.preventDefault();
        return;
      }
      if (event.key !== 'Escape') return;
      if (isTextInput(event.target) || isTextInput(doc.activeElement)) return;
      const inspector = doc.querySelector('.hist-inspector[data-close-href]');
      if (!inspector) return;
      const closeHref = inspector.getAttribute('data-close-href');
      if (closeHref) {
        closeInspector(closeHref);
      }
    }

    function onPopState() {
      syncOpenParams();
      refreshLiveInPlace().catch(() => {});
    }

    function bindFilters() {
      const form = doc.getElementById(FORM_ID);
      if (!form || typeof form.addEventListener !== 'function') return;
      const submit = () => {
        if (typeof form.requestSubmit === 'function') {
          form.requestSubmit();
        } else if (typeof form.submit === 'function') {
          form.submit();
        }
      };
      form.addEventListener('change', (event) => {
        if (event.target && event.target.tagName === 'SELECT') submit();
      });
      bindDayField(form, submit);
    }

    function bindDayField(form, submit) {
      let typed = false;
      const on = (type, handle) => form.addEventListener(type, (event) => {
        if (event.target?.type === 'date') handle(event.target, event);
      });
      on('keydown', (_, event) => {
        if (!event.altKey && TYPING_KEYS.test(event.key)) typed = true;
      });
      on('pointerdown', () => {
        typed = false;
      });
      on('change', () => {
        if (!typed) submit();
      });
      on('focusout', (field) => {
        const changed = typed && !field.validity?.badInput && field.value !== field.defaultValue;
        typed = false;
        if (changed) submit();
      });
    }

    function observeLive() {
      doc.addEventListener(REFRESHED_EVENT, () => {
        applyGroupState(doc.getElementById(LIVE_ID));
        returnFocus();
      });
    }

    function start() {
      if (typeof doc.addEventListener === 'function') {
        doc.addEventListener('click', onClick);
        doc.addEventListener('keydown', onKeyDown);
      }
      if (typeof env.addEventListener === 'function') {
        env.addEventListener('popstate', onPopState);
      }
      bindFilters();
      observeLive();
    }

    return { start, toggleGroup, applyGroupState, handleCopy, selectInPlace, onClick, onKeyDown, onPopState };
  }

  const api = { createHistoryController };
  root.QWHistory = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    createHistoryController(root).start();
  }
})(globalThis);
