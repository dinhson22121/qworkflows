(function (root) {
  const LIVE_ID = 'live';
  const REFRESHED_EVENT = 'qw:refreshed';
  const FORM_ID = 'hist-filter-form';
  const COPIED_RESET_MS = 1800;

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

    function setGroupOpen(container, btn, id, isOpen) {
      btn.setAttribute('aria-expanded', isOpen ? 'true' : 'false');
      container.querySelectorAll('[data-parent-group]').forEach((row) => {
        if (row.getAttribute('data-parent-group') === id) {
          row.hidden = !isOpen;
        }
      });
    }

    function toggleGroup(btn) {
      const id = btn.getAttribute('data-group-toggle');
      if (!id) return;
      const container = doc.getElementById(LIVE_ID) || doc;
      const nextOpen = btn.getAttribute('aria-expanded') !== 'true';
      if (nextOpen) {
        expanded.add(id);
        collapsed.delete(id);
      } else {
        collapsed.add(id);
        expanded.delete(id);
      }
      setGroupOpen(container, btn, id, nextOpen);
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
      const row = doc.querySelector(`[data-focus-key="${returnKey}"]`);
      returnKey = null;
      if (doc.activeElement && doc.activeElement !== doc.body) return;
      const usable = row && !row.closest('tr')?.hidden;
      (usable ? row : doc.querySelector('.hist-search-input'))?.focus({ preventScroll: true });
    }

    function closeInspector(href) {
      rememberSelection();
      selectInPlace(href);
    }

    function selectInPlace(href) {
      if (!href) return;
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
        if (isModifiedClick(event)) return;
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
      const row = target.closest('[data-select-href]');
      if (row) {
        selectInPlace(row.getAttribute('data-select-href'));
      }
    }

    function onKeyDown(event) {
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
      refreshLiveInPlace().catch(() => {});
    }

    function bindFilters() {
      const form = doc.getElementById(FORM_ID);
      if (!form || typeof form.addEventListener !== 'function') return;
      form.addEventListener('change', (event) => {
        if (event.target && event.target.tagName === 'SELECT') {
          if (typeof form.requestSubmit === 'function') {
            form.requestSubmit();
          } else if (typeof form.submit === 'function') {
            form.submit();
          }
        }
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
