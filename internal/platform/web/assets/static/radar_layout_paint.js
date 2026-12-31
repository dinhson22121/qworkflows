(function (root) {
  const model = root.QWRadarModel ?? require('./radar_layout_model.js');
  const { savedMaps, centreOf, placeCards, lineEnds, sparkAt, withOrdinals } = model;
  const OWNER_ID = 'owner';
  const NODE = '[data-radar-node]';
  const SHAPE_BY_CLASS = Object.freeze({ 'radar-wide': 'wide', 'radar-narrow': 'narrow' });

  function format(value) {
    return String(Math.round(value * 100) / 100);
  }

  function numberAttr(node, name) {
    return Number(node.getAttribute(name));
  }

  function setIfChanged(node, name, value) {
    if (node.getAttribute(name) !== value) node.setAttribute(name, value);
  }

  function serverPosition(node, memory) {
    const written = memory.written.get(node);
    const untouched = written && node.getAttribute('x') === written.x && node.getAttribute('y') === written.y;
    const base = (untouched && memory.base.get(node)) || { x: numberAttr(node, 'x'), y: numberAttr(node, 'y') };
    memory.base.set(node, base);
    return base;
  }

  function readCanvas(svg, memory) {
    const [, , width, height] = (svg.getAttribute('viewBox') ?? '').trim().split(/\s+/).map(Number);
    const parents = new Map([...svg.querySelectorAll('line[data-to]')].map((line) => [line.getAttribute('data-to'), line.getAttribute('data-from')]));
    const cards = withOrdinals([...svg.querySelectorAll(NODE)]
      .filter((node) => node.getAttribute('data-radar-node') !== OWNER_ID)
      .map((node) => {
        const base = serverPosition(node, memory);
        return {
          id: node.getAttribute('data-radar-node'),
          slot: node.getAttribute('data-radar-slot') ?? '',
          parent: parents.get(node.getAttribute('data-radar-node')),
          x: base.x,
          y: base.y,
          w: numberAttr(node, 'width'),
          h: numberAttr(node, 'height'),
          node,
        };
      }));
    const circle = svg.querySelector('.radar-owner');
    return {
      canvas: { width, height },
      cards,
      owner: { cx: numberAttr(circle, 'cx'), cy: numberAttr(circle, 'cy'), r: numberAttr(circle, 'r') },
      ownerNode: svg.querySelector('[data-radar-node="owner"]'),
    };
  }

  function shapeOf(svg) {
    const name = Object.keys(SHAPE_BY_CLASS).find((className) => svg.classList.contains(className));
    return SHAPE_BY_CLASS[name] ?? 'wide';
  }

  function planCanvas(svg, store, live, memory) {
    const shape = shapeOf(svg);
    const model = readCanvas(svg, memory);
    return { svg, shape, model, placed: placeCards(model, savedMaps(store[shape], model.canvas, live)) };
  }

  function centreIn(plan, id) {
    if (id === OWNER_ID) return plan.placed.owner;
    const index = plan.model.cards.findIndex((card) => card.id === id);
    return index === -1 ? null : centreOf(plan.placed.cards[index]);
  }

  function cardOf(plan, id) {
    const card = plan.model.cards.find((other) => other.id === id);
    return card ? { id, slot: card.slot, ordinal: card.ordinal } : { id, slot: OWNER_ID, ordinal: 0 };
  }

  function paintCard(node, rect, memory) {
    const x = format(rect.x);
    const y = format(rect.y);
    setIfChanged(node, 'x', x);
    setIfChanged(node, 'y', y);
    memory.written.set(node, { x, y });
  }

  function paintOwner(ownerNode, owner, server) {
    const dx = owner.cx - server.cx;
    const dy = owner.cy - server.cy;
    if (dx === 0 && dy === 0) {
      ownerNode.removeAttribute('transform');
      return;
    }
    setIfChanged(ownerNode, 'transform', `translate(${format(dx)} ${format(dy)})`);
  }

  function geometryOf(plan) {
    const geometry = new Map([[OWNER_ID, { x: plan.placed.owner.cx, y: plan.placed.owner.cy, r: plan.model.owner.r }]]);
    plan.model.cards.forEach((card, index) => {
      const rect = plan.placed.cards[index];
      geometry.set(card.id, { x: rect.x + rect.w / 2, y: rect.y + rect.h / 2, hw: rect.w / 2, hh: rect.h / 2 });
    });
    return geometry;
  }

  function paintLine(line, ends) {
    setIfChanged(line, 'x1', format(ends.start.x));
    setIfChanged(line, 'y1', format(ends.start.y));
    setIfChanged(line, 'x2', format(ends.end.x));
    setIfChanged(line, 'y2', format(ends.end.y));
  }

  function paintSpark(spark, ends) {
    const at = sparkAt(ends);
    setIfChanged(spark, 'cx', format(at.x));
    setIfChanged(spark, 'cy', format(at.y));
    if (!at.visible) spark.setAttribute('display', 'none');
    else spark.removeAttribute('display');
  }

  function paintEdges(svg, geometry) {
    svg.querySelectorAll('line[data-from][data-to]').forEach((line) => {
      const from = geometry.get(line.getAttribute('data-from'));
      const to = geometry.get(line.getAttribute('data-to'));
      if (from && to) paintLine(line, lineEnds(from, to));
    });
    svg.querySelectorAll('circle[data-from][data-to]').forEach((spark) => {
      const from = geometry.get(spark.getAttribute('data-from'));
      const to = geometry.get(spark.getAttribute('data-to'));
      if (from && to) paintSpark(spark, lineEnds(from, to));
    });
  }

  function paintPlan(plan, memory) {
    plan.model.cards.forEach((card, index) => paintCard(card.node, plan.placed.cards[index], memory));
    paintOwner(plan.model.ownerNode, plan.placed.owner, plan.model.owner);
    paintEdges(plan.svg, geometryOf(plan));
  }

  function svgPoint(svg, clientX, clientY) {
    const point = svg.createSVGPoint();
    point.x = clientX;
    point.y = clientY;
    const matrix = svg.getScreenCTM();
    const local = matrix ? point.matrixTransform(matrix.inverse()) : point;
    return { x: local.x, y: local.y };
  }

  function storageOf(win) {
    try {
      return win.localStorage;
    } catch {
      return null;
    }
  }

  const api = {
    format,
    numberAttr,
    setIfChanged,
    serverPosition,
    readCanvas,
    shapeOf,
    planCanvas,
    centreIn,
    cardOf,
    paintCard,
    paintOwner,
    geometryOf,
    paintLine,
    paintSpark,
    paintEdges,
    paintPlan,
    svgPoint,
    storageOf,
  };
  root.QWRadarPaint = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  }
})(globalThis);
