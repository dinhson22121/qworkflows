(function (root) {
  'use strict';

  function formatPattern(pattern, percent) {
    const value = Math.max(0, Math.min(100, Math.round(Number(percent) || 0)));
    return String(pattern || '').replace('%d', String(value)).replace('%%', '%');
  }

  function applyReadingProgress(el, payload) {
    if (!el || !payload || typeof payload !== 'object') return;
    if (!payload.active) {
      el.hidden = true;
      el.textContent = '';
      return;
    }
    el.textContent = formatPattern(el.dataset?.pattern, payload.percent);
    el.hidden = false;
  }

  function attach(doc, stream) {
    const el = doc?.getElementById?.('qw-reading-progress');
    if (!el || !stream || typeof stream.addEventListener !== 'function') return;
    stream.addEventListener('reading_progress', (ev) => {
      try {
        applyReadingProgress(el, JSON.parse(ev.data || '{}'));
      } catch {
      }
    });
  }

  if (root.document && root.QWStream && typeof root.QWStream.shared === 'function') {
    attach(root.document, root.QWStream.shared());
  }

  const api = { applyReadingProgress, formatPattern, attach };
  root.QWReading = api;
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
})(globalThis);
