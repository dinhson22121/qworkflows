(function (root) {
  const MIN_CHUNK = 2;
  const MAX_CHUNK = 4;
  const PREVIEW_MAX_CHARS = 80;
  const DEFAULT_COLLAPSE_AFTER_LINES = 6;
  const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';
  const LINE_BREAK = /\r?\n/;
  const TRAILING_BREAKS = /(\r?\n)+$/;
  const ELLIPSIS = '…';

  function chunkSize(random) {
    const span = MAX_CHUNK - MIN_CHUNK + 1;
    return MIN_CHUNK + Math.min(span - 1, Math.floor(random() * span));
  }

  function nextChunk(text, shown, random) {
    return Math.min(text.length, shown + chunkSize(random));
  }

  function isTyping(shown, total) {
    return shown < total;
  }

  function summarizeResult(text, collapseAfterLines = DEFAULT_COLLAPSE_AFTER_LINES) {
    const value = String(text ?? '');
    const content = value.replace(TRAILING_BREAKS, '');
    const lines = content === '' ? 0 : content.split(LINE_BREAK).length;
    const firstLine = value.split(LINE_BREAK, 1)[0];
    const preview = firstLine.length > PREVIEW_MAX_CHARS
      ? `${firstLine.slice(0, PREVIEW_MAX_CHARS - 1)}${ELLIPSIS}`
      : firstLine;
    return { lines, preview, collapsed: lines > collapseAfterLines };
  }

  function isWithinBacklog(queued, maxQueued) {
    return queued <= maxQueued;
  }

  function formatLines(template, count) {
    return String(template ?? '').replace('%d', String(count));
  }

  function prefersReducedMotion(win) {
    try {
      return Boolean(
        win && typeof win.matchMedia === 'function' && win.matchMedia(REDUCED_MOTION_QUERY).matches
      );
    } catch {
      return false;
    }
  }

  root.QWTyping = {
    chunkSize,
    nextChunk,
    isTyping,
    isWithinBacklog,
    summarizeResult,
    formatLines,
    prefersReducedMotion,
  };
  if (typeof module !== 'undefined') {
    module.exports = root.QWTyping;
  }
})(globalThis);
