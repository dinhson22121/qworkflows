(function (root) {
  const layoutModel = root.QWRadarModel ?? require('./radar_layout_model.js');
  const model3d = root.QWRadar3DModel ?? require('./radar_3d_model.js');
  const paint3d = root.QWRadar3DPaint ?? require('./radar_3d_paint.js');

  const VIEW_ATTR = 'data-graph-view';
  const VIEW_3D = '3d';
  const VIEW_EVENT = 'qw:graphview';
  const REFRESHED_EVENT = 'qw:refreshed';
  const CANVAS = '.radar-canvas';
  const RESET = '[data-radar-reset]';
  const ROTATING_CLASS = 'is-rotating';
  const DRAG_THRESHOLD = 5;
  const YAW_PER_PX = 0.45;
  const TILT_PER_PX = 0.35;
  const KEY_YAW = 12;
  const KEY_YAW_LARGE = 24;
  const KEY_TILT = 5;
  const KEY_TILT_LARGE = 10;
  const EASE_DURATION = 200;
  const DRAG_BLEND_MS = 180;
  const DRAG_BLEND_MIN = 0.14;
  const DRAG_BLEND_MAX = 0.35;
  const KEY_BLEND_STEP = 0.25;
  const KEY_SETTLE_MS = 180;

  function is3D(doc) {
    return doc.documentElement?.getAttribute?.(VIEW_ATTR) === VIEW_3D;
  }

  function storageOf(win) {
    try {
      return win.localStorage;
    } catch {
      return null;
    }
  }

  function prefersReducedMotion(win) {
    try {
      return Boolean(win.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches);
    } catch {
      return false;
    }
  }

  function nowMs(win, ts) {
    if (typeof ts === 'number' && Number.isFinite(ts)) return ts;
    if (typeof win.performance?.now === 'function') return win.performance.now();
    return Date.now();
  }

  function createContext(win) {
    return {
      win,
      doc: win.document,
      tracker: {
        spokesBase: new WeakMap(),
        spokesWritten: new WeakMap(),
        viewBoxBase: new WeakMap(),
        viewBoxWritten: new WeakMap(),
        labelBase: new WeakMap(),
        cardIds: new WeakMap(),
        lastOffsets: new WeakMap(),
      },
      memory: { written: new WeakMap(), base: new WeakMap() },
      state: {
        angle: model3d.readAngle(storageOf(win)),
        blend: 1,
        ease: null,
        keyTimer: null,
        drag: null,
        press: null,
        suppressClick: false,
        frame: null,
        was3D: false,
        focusedCanvas: null,
      },
    };
  }

  function canvasesOf(ctx) {
    return [...ctx.doc.querySelectorAll(CANVAS)];
  }

  function canvasKey(svg) {
    return svg.classList?.contains?.('radar-narrow') ? 'radar-narrow' : 'radar-wide';
  }

  function saveAngle(ctx) {
    model3d.writeAngle(storageOf(ctx.win), ctx.state.angle);
  }

  function updateReset(ctx) {
    const button = ctx.doc.querySelector(RESET);
    if (!button) return;
    const store = layoutModel.readStore(storageOf(ctx.win));
    const layoutChanged = layoutModel.anyEntries(store);
    const angleChanged = is3D(ctx.doc) && !model3d.isDefaultAngle(ctx.state.angle);
    button.hidden = !(layoutChanged || angleChanged);
  }

  function clearKeyTimer(ctx) {
    if (ctx.state.keyTimer === null) return;
    ctx.win.clearTimeout?.(ctx.state.keyTimer);
    ctx.state.keyTimer = null;
  }

  function cancelFrame(ctx) {
    if (ctx.state.frame === null) return;
    ctx.win.cancelAnimationFrame?.(ctx.state.frame);
    ctx.state.frame = null;
  }

  function cancelEase(ctx) {
    clearKeyTimer(ctx);
    ctx.state.ease = null;
  }

  function applyAll(ctx) {
    const store = layoutModel.readStore(storageOf(ctx.win));
    if (!is3D(ctx.doc)) {
      cancelEase(ctx);
      cancelFrame(ctx);
      ctx.state.blend = 1;
      if (ctx.state.was3D) {
        ctx.state.was3D = false;
        canvasesOf(ctx).forEach((svg) => {
          paint3d.restoreFlat(svg, paint3d.captureFlat(svg, ctx.tracker), store, ctx.memory, ctx.doc.activeElement, ctx.tracker);
        });
      }
      updateReset(ctx);
      return;
    }
    ctx.state.was3D = true;
    canvasesOf(ctx).forEach((svg) => paint3d.applyOne(ctx, svg, store));
    updateReset(ctx);
  }

  function captureDragOffsets(ctx) {
    const offsets = new Map();
    let maxDist = 0;
    canvasesOf(ctx).forEach((svg) => {
      const entry = ctx.tracker.lastOffsets.get(svg);
      if (!entry) return;
      offsets.set(svg, entry.map);
      maxDist = Math.max(maxDist, entry.maxDist);
    });
    return { offsets, maxDist };
  }

  function stepDragBlend(ctx, now) {
    const drag = ctx.state.drag;
    if (!drag || ctx.state.blend <= 0) return;
    const dt = Math.max(0, now - drag.lastTime);
    drag.lastTime = now;
    const maxStep = drag.maxDist > 0 ? Math.min(DRAG_BLEND_MAX, 7 / drag.maxDist) : DRAG_BLEND_MAX;
    const drop = Math.min(maxStep, Math.max(DRAG_BLEND_MIN, dt / DRAG_BLEND_MS));
    ctx.state.blend = Math.max(0, ctx.state.blend - drop);
  }

  function stepEase(ctx, now) {
    const ease = ctx.state.ease;
    if (!ease) return;
    const rawT = ease.duration > 0 ? (now - ease.start) / ease.duration : 1;
    if (rawT >= 1) {
      ctx.state.blend = ease.to;
      ctx.state.ease = null;
      return;
    }
    const eased = model3d.easeOutCubic(Math.max(0, rawT));
    ctx.state.blend = ease.from + (ease.to - ease.from) * eased;
  }

  function tickFrame(ctx, ts) {
    ctx.state.frame = null;
    const now = nowMs(ctx.win, ts);
    if (ctx.state.drag && ctx.state.blend > 0) stepDragBlend(ctx, now);
    else if (ctx.state.ease) stepEase(ctx, now);
    applyAll(ctx);
    if (ctx.state.ease && is3D(ctx.doc)) scheduleRender(ctx);
  }

  function scheduleRender(ctx) {
    if (ctx.state.frame !== null) return;
    ctx.state.frame = ctx.win.requestAnimationFrame((ts) => tickFrame(ctx, ts));
  }

  function startEase(ctx, target, duration) {
    cancelEase(ctx);
    if (prefersReducedMotion(ctx.win) || Math.abs(ctx.state.blend - target) < 0.001) {
      ctx.state.blend = target;
      applyAll(ctx);
      return;
    }
    ctx.state.ease = {
      from: ctx.state.blend,
      to: target,
      start: nowMs(ctx.win),
      duration,
    };
    scheduleRender(ctx);
  }

  function setRotating(ctx, on) {
    canvasesOf(ctx).forEach((svg) => svg.classList.toggle(ROTATING_CLASS, on));
  }

  function finishDrag(ctx, commit) {
    const drag = ctx.state.drag;
    ctx.state.press = null;
    if (!drag) return;
    cancelFrame(ctx);
    setRotating(ctx, false);
    ctx.state.drag = null;
    if (commit) saveAngle(ctx);
    ctx.state.suppressClick = true;
    if (!commit || !is3D(ctx.doc) || prefersReducedMotion(ctx.win)) {
      cancelEase(ctx);
      ctx.state.blend = 1;
      applyAll(ctx);
      return;
    }
    applyAll(ctx);
    startEase(ctx, 1, EASE_DURATION);
  }

  function onPointerDown(ctx, event) {
    if (!event.target?.closest?.(CANVAS)) ctx.state.focusedCanvas = null;
    if (!is3D(ctx.doc) || event.button !== 0) return;
    const svg = event.target?.closest?.(CANVAS);
    if (!svg) return;
    ctx.state.suppressClick = false;
    ctx.state.press = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      yaw: ctx.state.angle.yaw,
      tilt: ctx.state.angle.tilt,
    };
  }

  function onPointerMove(ctx, event) {
    const press = ctx.state.press;
    if (!press || event.pointerId !== press.pointerId) return;
    if (!is3D(ctx.doc)) return finishDrag(ctx, false);
    const dx = event.clientX - press.startX;
    const dy = event.clientY - press.startY;
    if (!ctx.state.drag) {
      if (Math.hypot(dx, dy) < DRAG_THRESHOLD) return undefined;
      cancelEase(ctx);
      ctx.state.drag = { pointerId: press.pointerId, lastTime: nowMs(ctx.win), ...captureDragOffsets(ctx) };
      setRotating(ctx, true);
    }
    ctx.state.angle = model3d.sanitizeAngle({
      yaw: press.yaw + dx * YAW_PER_PX,
      tilt: press.tilt + dy * TILT_PER_PX,
    });
    scheduleRender(ctx);
    return undefined;
  }

  function onPointerUp(ctx, event) {
    const press = ctx.state.press;
    if (press && event.pointerId === press.pointerId) {
      if (ctx.state.drag) finishDrag(ctx, true);
      else ctx.state.press = null;
    }
    if (ctx.state.suppressClick) {
      ctx.win.setTimeout(() => {
        ctx.state.suppressClick = false;
      }, 0);
    }
  }

  function onKeyDown(ctx, event) {
    if (!is3D(ctx.doc)) return;
    const svg = event.target?.closest?.(CANVAS);
    if (!svg) return;
    const stepY = event.shiftKey ? KEY_YAW_LARGE : KEY_YAW;
    const stepT = event.shiftKey ? KEY_TILT_LARGE : KEY_TILT;
    if (event.key === 'Home') {
      event.preventDefault();
      resetAngle(ctx);
      return;
    }
    if (event.key === 'ArrowLeft') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw - stepY, tilt: ctx.state.angle.tilt });
    else if (event.key === 'ArrowRight') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw + stepY, tilt: ctx.state.angle.tilt });
    else if (event.key === 'ArrowUp') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw, tilt: ctx.state.angle.tilt - stepT });
    else if (event.key === 'ArrowDown') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw, tilt: ctx.state.angle.tilt + stepT });
    else return;
    event.preventDefault();
    saveAngle(ctx);
    if (prefersReducedMotion(ctx.win)) {
      cancelEase(ctx);
      ctx.state.blend = 1;
      applyAll(ctx);
      return;
    }
    clearKeyTimer(ctx);
    ctx.state.ease = null;
    ctx.state.blend = Math.max(0, ctx.state.blend - KEY_BLEND_STEP);
    applyAll(ctx);
    ctx.state.keyTimer = ctx.win.setTimeout(() => {
      ctx.state.keyTimer = null;
      if (is3D(ctx.doc) && !ctx.state.drag) startEase(ctx, 1, EASE_DURATION);
    }, KEY_SETTLE_MS);
  }

  function resetAngle(ctx) {
    if (ctx.state.drag) finishDrag(ctx, false);
    cancelEase(ctx);
    cancelFrame(ctx);
    ctx.state.press = null;
    ctx.state.blend = 1;
    ctx.state.angle = model3d.defaultAngle();
    saveAngle(ctx);
    applyAll(ctx);
  }

  function onClick(ctx, event) {
    if (ctx.state.suppressClick) {
      ctx.state.suppressClick = false;
      event.preventDefault();
      event.stopPropagation();
      return;
    }
    if (event.target?.closest?.(RESET)) resetAngle(ctx);
  }

  function onFilterSync(ctx, event) {
    if (!is3D(ctx.doc)) return;
    const id = event.target?.id;
    const name = event.target?.name;
    if (id === 'agent-search' || id === 'ws-filter-clear' || name === 'ws-status' || name === 'ws-family') {
      ctx.win.setTimeout(() => applyAll(ctx), 0);
    }
  }

  function onRefreshed(ctx) {
    applyAll(ctx);
    if (!is3D(ctx.doc) || !ctx.state.focusedCanvas) return;
    const active = ctx.doc.activeElement;
    if (active && active !== ctx.doc.body) return;
    const target = canvasesOf(ctx).find((svg) => canvasKey(svg) === ctx.state.focusedCanvas);
    target?.focus?.({ preventScroll: true });
  }

  function onStorage(ctx, event) {
    if (event.key !== null && event.key !== model3d.STORAGE_KEY) return;
    ctx.state.angle = model3d.readAngle(storageOf(ctx.win));
    applyAll(ctx);
  }

  function bind(win) {
    const ctx = createContext(win);
    const { doc } = ctx;
    doc.addEventListener('pointerdown', (e) => onPointerDown(ctx, e));
    doc.addEventListener('pointermove', (e) => onPointerMove(ctx, e));
    doc.addEventListener('pointerup', (e) => onPointerUp(ctx, e));
    doc.addEventListener('pointercancel', (e) => {
      if (ctx.state.press && e.pointerId === ctx.state.press.pointerId) finishDrag(ctx, false);
    });
    doc.addEventListener('keydown', (e) => onKeyDown(ctx, e));
    doc.addEventListener('focusin', (e) => {
      if (!is3D(doc)) return;
      const svg = e.target?.matches?.(CANVAS) ? e.target : null;
      ctx.state.focusedCanvas = svg ? canvasKey(svg) : null;
    });
    doc.addEventListener('focusout', (e) => {
      if (e.relatedTarget) ctx.state.focusedCanvas = null;
    });
    doc.addEventListener('click', (e) => onClick(ctx, e), true);
    doc.addEventListener('input', (e) => onFilterSync(ctx, e));
    doc.addEventListener('change', (e) => onFilterSync(ctx, e));
    doc.addEventListener('click', (e) => onFilterSync(ctx, e));
    doc.addEventListener(VIEW_EVENT, () => applyAll(ctx));
    doc.addEventListener(REFRESHED_EVENT, () => onRefreshed(ctx));
    win.addEventListener('storage', (e) => onStorage(ctx, e));
    applyAll(ctx);
    return {
      apply: () => applyAll(ctx),
      reset: () => resetAngle(ctx),
      hasCustomAngle: () => !model3d.isDefaultAngle(ctx.state.angle),
      getAngle: () => ({ ...ctx.state.angle }),
      getBlend: () => ctx.state.blend,
    };
  }

  let activeInstance = null;
  const api = {
    bind(win) {
      activeInstance = bind(win);
      return activeInstance;
    },
    hasCustomAngle() {
      return activeInstance ? activeInstance.hasCustomAngle() : false;
    },
  };
  root.QWRadar3D = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    api.bind(root);
  }
})(globalThis);
