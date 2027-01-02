(function (root) {
  const layoutPaint = root.QWRadarPaint ?? require('./radar_layout_paint.js');
  const model3d = root.QWRadar3DModel ?? require('./radar_3d_model.js');

  const NODE = '[data-radar-node]';
  const LAYER_CLASS = 'radar-3d-layer';
  const HINT_ID = 'radar-3d-hint';
  const OWNER_ID = 'owner';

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

  function applyOne(ctx, svg, store) {
    const flat = captureFlat(svg, ctx.tracker);
    setAttr(svg, 'viewBox', flat.viewBox);
    const { saved, scene } = buildScene(svg, flat, store, ctx.memory);
    const offsets = ctx.state.drag?.offsets?.get?.(svg) ?? null;
    const projected = model3d.projectScene(scene, ctx.state.angle, { blend: ctx.state.blend, offsets });
    if (!ctx.state.drag && ctx.tracker.lastOffsets) {
      ctx.tracker.lastOffsets.set(svg, model3d.offsetMap(projected.pureCards, projected.cards));
    }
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

  const api = {
    cardNodes,
    baseSpoke,
    baseViewBox,
    baseLabel,
    captureFlat,
    buildScene,
    ensureLayer,
    clearChildren,
    paintBackdrop,
    paintSpokes,
    paintOwner3D,
    paintEdges3D,
    applyDepthOrder,
    paintCards3D,
    setCanvasA11y,
    restoreFlat,
    applyOne,
  };
  root.QWRadar3DPaint = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  }
})(globalThis);
