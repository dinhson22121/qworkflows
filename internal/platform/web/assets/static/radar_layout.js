(function (root) {
  const model = root.QWRadarModel ?? require('./radar_layout_model.js');
  const paint = root.QWRadarPaint ?? require('./radar_layout_paint.js');
  const { emptyStore, readStore, writeStore, hasEntries, anyEntries, slotKey, fractionOf, rememberPlacement } = model;
  const { shapeOf, planCanvas, centreIn, cardOf, paintPlan, svgPoint, storageOf } = paint;
  const STORAGE_KEY = 'qw_radar_layout';
  const DRAG_THRESHOLD = 5;
  const HOLD_MS = 350;
  const HOLD_MOVE = 10;
  const NUDGE = 12;
  const NUDGE_LARGE = 48;
  const REFRESHED_EVENT = 'qw:refreshed';
  const CANVAS = '.radar-canvas';
  const NODE = '[data-radar-node]';
  const RESET = '[data-radar-reset]';
  const DRAGGING_CLASS = 'is-dragging';
  const ARROWS = Object.freeze({ ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] });

  function bind(win, options = {}) {
    const doc = win.document;
    const refreshServer = options.refreshServer ?? (() => root.QWLive?.refreshLive?.(win));
    const memory = { written: new WeakMap(), base: new WeakMap() };
    const state = { store: readStore(storageOf(win)), drag: null, press: null, suppressClick: false, dirty: false, frame: null };

    const canvases = () => [...doc.querySelectorAll(CANVAS)];
    const canvasOf = (shape) => canvases().find((svg) => shapeOf(svg) === shape) ?? null;
    const findNode = (svg, id) => [...svg.querySelectorAll(NODE)].find((node) => node.getAttribute('data-radar-node') === id) ?? null;
    const nodeAt = (target) => {
      const node = target?.closest?.(NODE);
      return node && node.closest(CANVAS) ? node : null;
    };
    const liveOf = (drag) => (drag?.centre ? { id: drag.id, key: slotKey(drag.card.slot, drag.card.ordinal), cx: drag.centre.cx, cy: drag.centre.cy } : null);
    const save = () => writeStore(storageOf(win), state.store);

    const is3D = () => doc.documentElement?.getAttribute?.('data-graph-view') === '3d';

    function updateReset() {
      const button = doc.querySelector(RESET);
      if (button) button.hidden = !(anyEntries(state.store) || (is3D() && Boolean(root.QWRadar3D?.hasCustomAngle?.())));
    }

    function applyAll() {
      if (is3D()) {
        updateReset();
        return;
      }
      const drag = state.drag;
      if (!anyEntries(state.store) && !drag) {
        if (state.dirty) {
          state.dirty = false;
          refreshServer();
        }
        updateReset();
        return;
      }
      canvases().forEach((svg) => {
        const shape = shapeOf(svg);
        const live = drag && drag.shape === shape ? liveOf(drag) : null;
        if (!hasEntries(state.store[shape]) && !live) return;
        paintPlan(planCanvas(svg, state.store, live, memory), memory);
        state.dirty = true;
      });
      updateReset();
    }

    function markDragging(drag, on) {
      const node = drag && canvasOf(drag.shape) && findNode(canvasOf(drag.shape), drag.id);
      node?.classList.toggle(DRAGGING_CLASS, on);
    }

    function clearPress() {
      if (state.press?.timer) win.clearTimeout(state.press.timer);
      state.press = null;
    }

    function cancelFrame() {
      if (state.frame === null) return;
      win.cancelAnimationFrame(state.frame);
      state.frame = null;
    }

    function finishDrag(commit) {
      const drag = state.drag;
      clearPress();
      if (!drag) return;
      cancelFrame();
      markDragging(drag, false);
      if (commit) rememberDrag(drag);
      state.drag = null;
      canvasOf(drag.shape)?.releasePointerCapture?.(drag.pointerId);
      state.suppressClick = true;
      applyAll();
    }

    function rememberDrag(drag) {
      const svg = canvasOf(drag.shape);
      const plan = svg && planCanvas(svg, state.store, liveOf(drag), memory);
      const centre = plan && centreIn(plan, drag.id);
      if (!centre) return;
      state.store = rememberPlacement(state.store, drag.shape, drag.card, fractionOf(centre, plan.model.canvas));
      save();
    }

    function startDrag() {
      const press = state.press;
      const svg = canvasOf(press.shape);
      const plan = svg && planCanvas(svg, state.store, null, memory);
      const centre = plan && centreIn(plan, press.id);
      if (!centre) return clearPress();
      state.drag = {
        id: press.id,
        shape: press.shape,
        touch: press.touch,
        pointerId: press.pointerId,
        anchor: press.anchor,
        pointer: press.anchor,
        origin: centre,
        centre,
        card: cardOf(plan, press.id),
      };
      svg.setPointerCapture?.(press.pointerId);
      markDragging(state.drag, true);
      return undefined;
    }

    function renderDrag() {
      state.frame = null;
      const drag = state.drag;
      if (!drag) return;
      if (!canvasOf(drag.shape) || !findNode(canvasOf(drag.shape), drag.id)) return finishDrag(false);
      applyAll();
      return markDragging(drag, true);
    }

    function moveDrag(event) {
      const drag = state.drag;
      const svg = canvasOf(drag.shape);
      if (!svg) return finishDrag(false);
      drag.pointer = svgPoint(svg, event.clientX, event.clientY);
      drag.centre = {
        cx: drag.origin.cx + drag.pointer.x - drag.anchor.x,
        cy: drag.origin.cy + drag.pointer.y - drag.anchor.y,
      };
      if (state.frame === null) state.frame = win.requestAnimationFrame(renderDrag);
      return undefined;
    }

    function onPointerDown(event) {
      if (is3D()) return;
      const node = nodeAt(event.target);
      if (!node || event.button !== 0) return;
      clearPress();
      state.suppressClick = false;
      const svg = node.closest(CANVAS);
      const touch = event.pointerType === 'touch';
      const press = {
        id: node.getAttribute('data-radar-node'),
        shape: shapeOf(svg),
        touch,
        pointerId: event.pointerId,
        start: { x: event.clientX, y: event.clientY },
        anchor: svgPoint(svg, event.clientX, event.clientY),
        held: false,
        timer: null,
      };
      if (touch) press.timer = win.setTimeout(() => holdElapsed(), HOLD_MS);
      state.press = press;
    }

    function holdElapsed() {
      if (!state.press || state.drag) return;
      state.press.held = true;
      startDrag();
    }

    function onPointerMove(event) {
      const press = state.press;
      if (!press || event.pointerId !== press.pointerId) return;
      if (state.drag) return moveDrag(event);
      const distance = Math.hypot(event.clientX - press.start.x, event.clientY - press.start.y);
      if (press.touch) {
        if (distance > HOLD_MOVE) clearPress();
        return undefined;
      }
      if (distance >= DRAG_THRESHOLD) {
        startDrag();
        if (state.drag) moveDrag(event);
      }
      return undefined;
    }

    function allowClicksAgain() {
      win.setTimeout(() => {
        state.suppressClick = false;
      }, 0);
    }

    function onPointerUp(event) {
      const press = state.press;
      if (press && event.pointerId === press.pointerId) {
        if (state.drag) moveDrag(event);
        if (state.drag) finishDrag(true);
        else clearPress();
      }
      if (state.suppressClick) allowClicksAgain();
    }

    function onPointerCancel(event) {
      if (state.press && event.pointerId === state.press.pointerId) finishDrag(false);
    }

    function placeNudged(node, dx, dy) {
      const svg = node.closest(CANVAS);
      const id = node.getAttribute('data-radar-node');
      const plan = planCanvas(svg, state.store, null, memory);
      const centre = centreIn(plan, id);
      if (!centre) return;
      const card = cardOf(plan, id);
      const target = { id, key: slotKey(card.slot, card.ordinal), cx: centre.cx + dx, cy: centre.cy + dy };
      const moved = planCanvas(svg, state.store, target, memory);
      state.store = rememberPlacement(state.store, shapeOf(svg), card, fractionOf(centreIn(moved, id), moved.model.canvas));
      save();
      applyAll();
    }

    function onKeyDown(event) {
      if (is3D()) return undefined;
      if (event.key === 'Escape' && state.drag) return finishDrag(false);
      const step = ARROWS[event.key];
      const node = nodeAt(event.target);
      if (!step || !event.altKey || !node) return undefined;
      event.preventDefault();
      if (state.drag) return undefined;
      const amount = event.shiftKey ? NUDGE_LARGE : NUDGE;
      return placeNudged(node, step[0] * amount, step[1] * amount);
    }

    function resetLayout() {
      if (state.drag) finishDrag(false);
      clearPress();
      state.store = emptyStore();
      save();
      applyAll();
    }

    function onClick(event) {
      if (state.suppressClick) {
        state.suppressClick = false;
        event.preventDefault();
        event.stopPropagation();
        return;
      }
      if (event.target?.closest?.(RESET)) resetLayout();
    }

    function onRefreshed() {
      const drag = state.drag;
      if (drag && !(canvasOf(drag.shape) && findNode(canvasOf(drag.shape), drag.id))) finishDrag(false);
      applyAll();
    }

    function onStorage(event) {
      if (event.key !== null && event.key !== STORAGE_KEY) return;
      state.store = readStore(storageOf(win));
      applyAll();
    }

    function preventInCanvas(event) {
      if (event.target?.closest?.(CANVAS)) event.preventDefault();
    }

    doc.addEventListener('pointerdown', onPointerDown);
    doc.addEventListener('pointermove', onPointerMove);
    doc.addEventListener('pointerup', onPointerUp);
    doc.addEventListener('pointercancel', onPointerCancel);
    doc.addEventListener('keydown', onKeyDown);
    doc.addEventListener('click', onClick, true);
    doc.addEventListener('dragstart', preventInCanvas);
    doc.addEventListener('selectstart', (event) => {
      if (state.press) event.preventDefault();
    });
    doc.addEventListener('contextmenu', (event) => {
      if (state.press?.held) event.preventDefault();
    });
    doc.addEventListener('touchmove', (event) => {
      if (state.drag?.touch) event.preventDefault();
    }, { passive: false });
    doc.addEventListener(REFRESHED_EVENT, onRefreshed);
    win.addEventListener('storage', onStorage);
    applyAll();
    return { apply: applyAll, reset: resetLayout };
  }

  const api = {
    bind,
  };
  root.QWRadarLayout = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind(root);
  }
})(globalThis);
