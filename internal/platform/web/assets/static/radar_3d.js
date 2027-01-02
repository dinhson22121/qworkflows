(function (root) {
  const layoutModel = root.QWRadarModel ?? require('./radar_layout_model.js');
  const layoutPaint = root.QWRadarPaint ?? require('./radar_layout_paint.js');
  const model3d = root.QWRadar3DModel ?? require('./radar_3d_model.js');

  const VIEW_ATTR = 'data-graph-view';
  const VIEW_3D = '3d';
  const VIEW_EVENT = 'qw:graphview';
  const REFRESHED_EVENT = 'qw:refreshed';
  const CANVAS = '.radar-canvas';
  const NODE = '[data-radar-node]';
  const RESET = '[data-radar-reset]';
  const LAYER_CLASS = 'radar-3d-layer';
  const ROTATING_CLASS = 'is-rotating';
  const HINT_ID = 'radar-3d-hint';
  const OWNER_ID = 'owner';
  const DRAG_THRESHOLD = 5;
  const YAW_PER_PX = 0.45;
  const TILT_PER_PX = 0.35;
  const KEY_YAW = 12;
  const KEY_YAW_LARGE = 24;
  const KEY_TILT = 5;
  const KEY_TILT_LARGE = 10;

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

  function fmt(value) {
    return String(Math.round(value * 100) / 100);
  }

  function setAttr(node, name, value) {
    if (node.getAttribute(name) !== value) node.setAttribute(name, value);
  }

  function svgEl(doc, ns, tag, attrs) {
    const el = doc.createElementNS && ns ? doc.createElementNS(ns, tag) : doc.createElement(tag);
    Object.entries(attrs).forEach(([name, value]) => el.setAttribute(name, String(value)));
    return el;
  }

  function cardNodes(svg) {
    return [...svg.querySelectorAll(NODE)].filter((el) => el.getAttribute('data-radar-node') !== OWNER_ID);
  }

  function baseSpoke(el, tracker) {
    const written = tracker.spokesWritten.get(el);
    const untouched = written
      && el.getAttribute('x1') === written.x1
      && el.getAttribute('y1') === written.y1
      && el.getAttribute('x2') === written.x2
      && el.getAttribute('y2') === written.y2;
    const base = (untouched && tracker.spokesBase.get(el)) || {
      el,
      x1: el.getAttribute('x1'),
      y1: el.getAttribute('y1'),
      x2: el.getAttribute('x2'),
      y2: el.getAttribute('y2'),
    };
    tracker.spokesBase.set(el, base);
    return base;
  }

  function baseViewBox(svg, tracker) {
    const current = svg.getAttribute('viewBox') ?? '';
    const written = tracker.viewBoxWritten.get(svg);
    const base = (written && current === written && tracker.viewBoxBase.get(svg)) || current;
    tracker.viewBoxBase.set(svg, base);
    return base;
  }

  function baseLabel(svg, tracker) {
    const current = svg.getAttribute('aria-label') ?? '';
    const label3d = svg.getAttribute('data-label-3d');
    const base = (label3d && current === label3d && tracker.labelBase.get(svg)) || current;
    tracker.labelBase.set(svg, base);
    return base;
  }

  function captureFlat(svg, tracker) {
    const rings = [...svg.querySelectorAll('.radar-ring')].map((el) => ({
      cx: Number(el.getAttribute('cx')),
      cy: Number(el.getAttribute('cy')),
      r: Number(el.getAttribute('r')),
    }));
    const spokes = [...svg.querySelectorAll('.radar-spoke')].map((el) => baseSpoke(el, tracker));
    const prevIds = tracker.cardIds.get(svg);
    const liveIds = cardNodes(svg).map((el) => el.getAttribute('data-radar-node'));
    const cardIds = prevIds ?? liveIds;
    if (!prevIds) tracker.cardIds.set(svg, cardIds);
    return {
      viewBox: baseViewBox(svg, tracker),
      label: baseLabel(svg, tracker),
      rings,
      spokes,
      cardIds,
    };
  }

  function buildScene(svg, flat, store, memory) {
    const saved = layoutPaint.planCanvas(svg, store, null, memory);
    const { canvas, owner, cards } = saved.model;
    const ownerPos = saved.placed.owner;
    const ringCenter = flat.rings[0] ? { x: flat.rings[0].cx, y: flat.rings[0].cy } : { x: owner.cx, y: owner.cy };
    const sceneCards = cards.map((card, index) => {
      const rect = saved.placed.cards[index];
      const anchor = card.node.querySelector?.('.radar-card');
      return {
        id: card.id,
        x: rect.x,
        y: rect.y,
        w: rect.w,
        h: rect.h,
        isLead: card.parent === OWNER_ID || !card.parent,
        hidden: Boolean(anchor?.classList?.contains?.('is-hidden')),
        node: card.node,
      };
    });
    const spokes = flat.spokes.map((s) => ({ x1: Number(s.x1), y1: Number(s.y1), x2: Number(s.x2), y2: Number(s.y2) }));
    const viewBox = model3d.stageSize(canvas, sceneCards.length);
    return {
      saved,
      scene: {
        canvas,
        viewBox,
        ringCenter,
        rings: flat.rings.map((r) => r.r),
        spokes,
        owner: { cx: ownerPos.cx, cy: ownerPos.cy, r: owner.r },
        cards: sceneCards,
      },
    };
  }

  function ensureLayer(doc, svg) {
    let layer = svg.querySelector(`.${LAYER_CLASS}`);
    if (layer) return layer;
    layer = svgEl(doc, svg.namespaceURI, 'g', { class: LAYER_CLASS, 'aria-hidden': 'true' });
    const first = svg.querySelector('.radar-owner-node') ?? svg.children?.[0] ?? null;
    if (first && svg.insertBefore) svg.insertBefore(layer, first);
    else svg.append(layer);
    return layer;
  }

  function clearChildren(node) {
    if (typeof node.replaceChildren === 'function') {
      node.replaceChildren();
      return;
    }
    while (node.children?.length) {
      const last = node.children[node.children.length - 1];
      if (node.removeChild) node.removeChild(last);
      else node.children.pop();
    }
  }

  function paintBackdrop(doc, layer, projected) {
    clearChildren(layer);
    const ns = layer.namespaceURI;
    const outer = projected.rings[projected.rings.length - 1];
    if (outer?.length) layer.append(svgEl(doc, ns, 'path', { class: 'radar-3d-disc', d: model3d.ringPath(outer) }));
    projected.rings.forEach((ring) => {
      layer.append(svgEl(doc, ns, 'path', { class: 'radar-3d-ring', d: model3d.ringPath(ring) }));
    });
    projected.cards.forEach((card) => {
      if (card.hidden) return;
      const rx = Math.max(8, Math.min(26, card.bw * 0.18));
      const ry = Math.max(4, rx * Math.max(0.32, projected.camera.cosT));
      layer.append(svgEl(doc, ns, 'ellipse', { class: 'radar-3d-shadow', cx: fmt(card.footX), cy: fmt(card.footY), rx: fmt(rx), ry: fmt(ry) }));
      layer.append(svgEl(doc, ns, 'circle', { class: 'radar-3d-dot', cx: fmt(card.footX), cy: fmt(card.footY), r: '2.5' }));
      layer.append(svgEl(doc, ns, 'line', { class: 'radar-3d-stem', x1: fmt(card.footX), y1: fmt(card.footY), x2: fmt(card.stemX), y2: fmt(card.stemY) }));
    });
  }

  function paintSpokes(flat, projected, tracker) {
    flat.spokes.forEach((spoke, index) => {
      const item = projected.spokes[index];
      if (!item) return;
      const coords = {
        x1: fmt(item.start.x),
        y1: fmt(item.start.y),
        x2: fmt(item.end.x),
        y2: fmt(item.end.y),
      };
      setAttr(spoke.el, 'x1', coords.x1);
      setAttr(spoke.el, 'y1', coords.y1);
      setAttr(spoke.el, 'x2', coords.x2);
      setAttr(spoke.el, 'y2', coords.y2);
      tracker.spokesWritten.set(spoke.el, coords);
    });
  }

  function paintOwner3D(ownerNode, serverOwner, projectedOwner) {
    if (!ownerNode) return;
    const tx = fmt(projectedOwner.x);
    const ty = fmt(projectedOwner.y);
    const s = fmt(projectedOwner.scale);
    const ox = fmt(-serverOwner.cx);
    const oy = fmt(-serverOwner.cy);
    setAttr(ownerNode, 'transform', `translate(${tx} ${ty}) scale(${s}) translate(${ox} ${oy})`);
  }

  function paintEdges3D(svg, projected) {
    const geometry = new Map([[OWNER_ID, { x: projected.owner.x, y: projected.owner.y, r: projected.owner.r }]]);
    projected.cards.forEach((card) => {
      geometry.set(card.id, { x: card.x, y: card.y, hw: card.bw / 2, hh: card.bh / 2 });
    });
    svg.querySelectorAll('line[data-from][data-to]').forEach((line) => {
      const from = geometry.get(line.getAttribute('data-from'));
      const to = geometry.get(line.getAttribute('data-to'));
      if (!from || !to) return;
      const ends = model3d.lineEnds(from, to);
      setAttr(line, 'x1', fmt(ends.start.x));
      setAttr(line, 'y1', fmt(ends.start.y));
      setAttr(line, 'x2', fmt(ends.end.x));
      setAttr(line, 'y2', fmt(ends.end.y));
    });
    svg.querySelectorAll('circle[data-from][data-to]').forEach((spark) => {
      const from = geometry.get(spark.getAttribute('data-from'));
      const to = geometry.get(spark.getAttribute('data-to'));
      if (!from || !to) return;
      const at = model3d.sparkAt(model3d.lineEnds(from, to));
      setAttr(spark, 'cx', fmt(at.x));
      setAttr(spark, 'cy', fmt(at.y));
      if (!at.visible) spark.setAttribute('display', 'none');
      else spark.removeAttribute('display');
    });
  }

  function containsActive(node, active) {
    if (!active) return false;
    return node === active || Boolean(node.contains?.(active));
  }

  function applyDepthOrder(svg, orderedNodes, active) {
    const current = cardNodes(svg);
    if (current.length === orderedNodes.length && current.every((n, i) => n === orderedNodes[i])) return;
    const focused = orderedNodes.find((node) => containsActive(node, active));
    if (!focused) {
      orderedNodes.forEach((node) => svg.append(node));
      return;
    }
    const pivot = orderedNodes.indexOf(focused);
    for (let i = 0; i < pivot; i += 1) {
      if (svg.insertBefore) svg.insertBefore(orderedNodes[i], focused);
    }
    for (let i = pivot + 1; i < orderedNodes.length; i += 1) {
      svg.append(orderedNodes[i]);
    }
  }

  function paintCards3D(svg, sceneCards, projected, active) {
    const byId = new Map(sceneCards.map((c) => [c.id, c]));
    projected.cards.forEach((card) => {
      const source = byId.get(card.id);
      if (!source) return;
      const fx = Number(source.node.getAttribute('x'));
      const fy = Number(source.node.getAttribute('y'));
      const tf = `translate(${fmt(card.left)} ${fmt(card.top)}) scale(${fmt(card.scale)}) translate(${fmt(-fx)} ${fmt(-fy)})`;
      setAttr(source.node, 'transform', tf);
    });
    const orderedNodes = projected.order.map((id) => byId.get(id)?.node).filter(Boolean);
    applyDepthOrder(svg, orderedNodes, active);
  }

  function setCanvasA11y(svg, flat, active3d) {
    if (active3d) {
      setAttr(svg, 'tabindex', '0');
      const label3d = svg.getAttribute('data-label-3d');
      if (label3d) setAttr(svg, 'aria-label', label3d);
      setAttr(svg, 'aria-describedby', HINT_ID);
      return;
    }
    svg.removeAttribute('tabindex');
    if (flat.label) setAttr(svg, 'aria-label', flat.label);
    svg.removeAttribute('aria-describedby');
  }

  function restoreFlat(svg, flat, store, memory, active, tracker) {
    setAttr(svg, 'viewBox', flat.viewBox);
    tracker.viewBoxWritten.delete(svg);
    setCanvasA11y(svg, flat, false);
    const layer = svg.querySelector(`.${LAYER_CLASS}`);
    if (layer?.parentNode?.removeChild) layer.parentNode.removeChild(layer);
    else if (layer?.remove) layer.remove();
    flat.spokes.forEach((s) => {
      setAttr(s.el, 'x1', s.x1);
      setAttr(s.el, 'y1', s.y1);
      setAttr(s.el, 'x2', s.x2);
      setAttr(s.el, 'y2', s.y2);
      tracker.spokesWritten.delete(s.el);
    });
    const nodes = cardNodes(svg);
    nodes.forEach((node) => node.removeAttribute('transform'));
    const byId = new Map(nodes.map((n) => [n.getAttribute('data-radar-node'), n]));
    const restoredOrder = flat.cardIds.map((id) => byId.get(id)).filter(Boolean);
    nodes.forEach((n) => {
      if (!restoredOrder.includes(n)) restoredOrder.push(n);
    });
    applyDepthOrder(svg, restoredOrder, active);
    layoutPaint.paintPlan(layoutPaint.planCanvas(svg, store, null, memory), memory);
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
      },
      memory: { written: new WeakMap(), base: new WeakMap() },
      state: {
        angle: model3d.readAngle(storageOf(win)),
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

  function applyOne(ctx, svg, store) {
    const flat = captureFlat(svg, ctx.tracker);
    setAttr(svg, 'viewBox', flat.viewBox);
    const { saved, scene } = buildScene(svg, flat, store, ctx.memory);
    const projected = model3d.projectScene(scene, ctx.state.angle);
    const nextViewBox = `0 0 ${fmt(projected.viewBox.width)} ${fmt(projected.viewBox.height)}`;
    setAttr(svg, 'viewBox', nextViewBox);
    ctx.tracker.viewBoxWritten.set(svg, nextViewBox);
    setCanvasA11y(svg, flat, true);
    paintBackdrop(ctx.doc, ensureLayer(ctx.doc, svg), projected);
    paintSpokes(flat, projected, ctx.tracker);
    paintOwner3D(saved.model.ownerNode, saved.model.owner, projected.owner);
    paintCards3D(svg, scene.cards, projected, ctx.doc.activeElement);
    paintEdges3D(svg, projected);
  }

  function applyAll(ctx) {
    const store = layoutModel.readStore(storageOf(ctx.win));
    if (!is3D(ctx.doc)) {
      if (ctx.state.was3D) {
        ctx.state.was3D = false;
        canvasesOf(ctx).forEach((svg) => {
          restoreFlat(svg, captureFlat(svg, ctx.tracker), store, ctx.memory, ctx.doc.activeElement, ctx.tracker);
        });
      }
      updateReset(ctx);
      return;
    }
    ctx.state.was3D = true;
    canvasesOf(ctx).forEach((svg) => applyOne(ctx, svg, store));
    updateReset(ctx);
  }

  function scheduleRender(ctx) {
    if (ctx.state.frame !== null) return;
    ctx.state.frame = ctx.win.requestAnimationFrame(() => {
      ctx.state.frame = null;
      applyAll(ctx);
    });
  }

  function setRotating(ctx, on) {
    canvasesOf(ctx).forEach((svg) => svg.classList.toggle(ROTATING_CLASS, on));
  }

  function finishDrag(ctx, commit) {
    const drag = ctx.state.drag;
    ctx.state.press = null;
    if (!drag) return;
    if (ctx.state.frame !== null) {
      ctx.win.cancelAnimationFrame(ctx.state.frame);
      ctx.state.frame = null;
    }
    setRotating(ctx, false);
    ctx.state.drag = null;
    if (commit) saveAngle(ctx);
    ctx.state.suppressClick = true;
    applyAll(ctx);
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
      ctx.state.drag = { pointerId: press.pointerId };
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
    if (event.key === 'ArrowLeft') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw - stepY, tilt: ctx.state.angle.tilt });
    else if (event.key === 'ArrowRight') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw + stepY, tilt: ctx.state.angle.tilt });
    else if (event.key === 'ArrowUp') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw, tilt: ctx.state.angle.tilt - stepT });
    else if (event.key === 'ArrowDown') ctx.state.angle = model3d.sanitizeAngle({ yaw: ctx.state.angle.yaw, tilt: ctx.state.angle.tilt + stepT });
    else if (event.key === 'Home') ctx.state.angle = model3d.defaultAngle();
    else return;
    event.preventDefault();
    saveAngle(ctx);
    applyAll(ctx);
  }

  function resetAngle(ctx) {
    if (ctx.state.drag) finishDrag(ctx, false);
    ctx.state.press = null;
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
