(function (root) {
  const PAT_BUTTON = '[data-ov-pat]';
  const LOOK_BUTTON = '[data-ov-look]';
  const CARD = '[data-companion-card]';
  const STAGE = '[data-companion-stage]';
  const GESTURE_EVENT = 'qw:companion-gesture';
  const LOOK_EVENT = 'qw:companion-look';
  const PAUSED_EVENT = 'qw:companion-paused';
  const PAT_GESTURE = 'headpat';
  const LOOK_KEY = 'qw-companion-look';

  function readStore(env, key) {
    try {
      return env.localStorage?.getItem(key) ?? null;
    } catch {
      return null;
    }
  }

  function writeStore(env, key, value) {
    try {
      env.localStorage?.setItem(key, value);
    } catch {
      return;
    }
  }

  function isReduced(env) {
    return Boolean(env.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches);
  }

  function isStagePaused(card) {
    return Boolean(card?.querySelector?.(STAGE)?.classList?.contains?.('is-paused'));
  }

  function createOverviewController(env) {
    let wantLook = readStore(env, LOOK_KEY) !== '0';

    function effectiveLook(card) {
      return wantLook && !isReduced(env) && !isStagePaused(card);
    }

    function paintLook() {
      const btn = env.document.querySelector(LOOK_BUTTON);
      if (!btn || typeof btn.setAttribute !== 'function') return;
      const card = env.document.querySelector(CARD);
      const enabled = effectiveLook(card);
      btn.setAttribute('aria-pressed', String(enabled));
      const label = btn.querySelector?.('.ov4-pill-label');
      const text = enabled ? btn.dataset?.labelOn : btn.dataset?.labelOff;
      if (label && text) label.textContent = text;
      card?.dispatchEvent?.(new env.CustomEvent(LOOK_EVENT, { detail: { enabled } }));
    }

    function onClick(event) {
      if (event.target?.closest?.(PAT_BUTTON)) {
        env.document.querySelector(CARD)?.dispatchEvent?.(
          new env.CustomEvent(GESTURE_EVENT, { detail: { gesture: PAT_GESTURE } }),
        );
        return;
      }
      if (!event.target?.closest?.(LOOK_BUTTON)) return;
      if (isReduced(env) || isStagePaused(env.document.querySelector(CARD))) {
        wantLook = false;
      } else {
        wantLook = !wantLook;
        writeStore(env, LOOK_KEY, wantLook ? '1' : '0');
      }
      paintLook();
    }

    function start() {
      env.document.addEventListener('click', onClick);
      env.document.querySelector(CARD)?.addEventListener?.(PAUSED_EVENT, paintLook);
      paintLook();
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
