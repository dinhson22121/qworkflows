(function (root) {
  const PAT_BUTTON = '[data-ov-pat]';
  const CARD = '[data-companion-card]';
  const GESTURE_EVENT = 'qw:companion-gesture';
  const PAT_GESTURE = 'headpat';

  function createOverviewController(env) {
    function onClick(event) {
      if (!event.target?.closest?.(PAT_BUTTON)) return;
      env.document.querySelector(CARD)?.dispatchEvent(
        new env.CustomEvent(GESTURE_EVENT, { detail: { gesture: PAT_GESTURE } }),
      );
    }

    function start() {
      env.document.addEventListener('click', onClick);
    }

    return { start };
  }

  const api = { createOverviewController };
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    createOverviewController(root).start();
  }
})(globalThis);
