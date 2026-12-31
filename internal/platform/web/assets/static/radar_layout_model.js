(function (root) {
  const STORAGE_KEY = 'qw_radar_layout';
  const VERSION = 1;
  const MAX_IDS = 200;
  const MAX_SLOTS = 200;
  const SUBAGENT_SLOT = 'sub|';
  const GAP = 8;
  const OWNER_ID = 'owner';
  const SPARK_MIN = 36;
  const SHAPES = Object.freeze(['wide', 'narrow']);

  function emptyShape() {
    return { ids: [], slots: [] };
  }

  function emptyStore() {
    return { v: VERSION, wide: emptyShape(), narrow: emptyShape() };
  }

  function isText(value) {
    return typeof value === 'string' && value !== '';
  }

  function isUnit(value) {
    return typeof value === 'number' && value >= 0 && value <= 1;
  }

  function isIdEntry(entry) {
    return Array.isArray(entry) && entry.length === 4 && isText(entry[0]) && isUnit(entry[1]) && isUnit(entry[2]) && isText(entry[3]);
  }

  function isSlotEntry(entry) {
    return Array.isArray(entry) && entry.length === 3 && isText(entry[0]) && isUnit(entry[1]) && isUnit(entry[2]);
  }

  function cleanShape(shape) {
    return {
      ids: Array.isArray(shape?.ids) ? shape.ids.filter(isIdEntry).slice(-MAX_IDS) : [],
      slots: Array.isArray(shape?.slots) ? shape.slots.filter(isSlotEntry).slice(-MAX_SLOTS) : [],
    };
  }

  function parseStore(raw) {
    if (raw?.v !== VERSION) return emptyStore();
    return { v: VERSION, wide: cleanShape(raw.wide), narrow: cleanShape(raw.narrow) };
  }

  function readStore(storage) {
    try {
      const raw = storage.getItem(STORAGE_KEY);
      return raw === null ? emptyStore() : parseStore(JSON.parse(raw));
    } catch {
      return emptyStore();
    }
  }

  function writeStore(storage, store) {
    try {
      storage.setItem(STORAGE_KEY, JSON.stringify(store));
      return true;
    } catch {
      return false;
    }
  }

  function hasEntries(shape) {
    return shape.ids.length > 0 || shape.slots.length > 0;
  }

  function anyEntries(store) {
    return SHAPES.some((name) => hasEntries(store[name]));
  }

  function slotKey(slot, ordinal) {
    return `${slot}#${ordinal}`;
  }

  function fractionOf(centre, canvas) {
    return { x: centre.cx / canvas.width, y: centre.cy / canvas.height };
  }

  function rememberPlacement(store, shape, card, fraction) {
    const key = slotKey(card.slot, card.ordinal);
    const current = store[shape];
    const ids = [...current.ids.filter(([id]) => id !== card.id), [card.id, fraction.x, fraction.y, key]].slice(-MAX_IDS);
    if (card.slot.startsWith(SUBAGENT_SLOT)) return { ...store, [shape]: { ...current, ids } };
    const slots = [...current.slots.filter(([slot]) => slot !== key), [key, fraction.x, fraction.y]].slice(-MAX_SLOTS);
    return { ...store, [shape]: { ids, slots } };
  }

  function savedMaps(shape, canvas, live) {
    const toCentre = (fx, fy) => ({ cx: fx * canvas.width, cy: fy * canvas.height });
    const ids = new Map(shape.ids.map(([id, fx, fy, key]) => [id, { ...toCentre(fx, fy), key }]));
    const slots = new Map(shape.slots.map(([key, fx, fy]) => [key, toCentre(fx, fy)]));
    if (live) ids.set(live.id, { cx: live.cx, cy: live.cy, key: live.key });
    return { ids, slots };
  }

  function clamp(value, low, high) {
    return Math.min(Math.max(value, low), Math.max(low, high));
  }

  function clampRect(rect, canvas) {
    return { ...rect, x: clamp(rect.x, 0, canvas.width - rect.w), y: clamp(rect.y, 0, canvas.height - rect.h) };
  }

  function rectAround(centre, size) {
    return { x: centre.cx - size.w / 2, y: centre.cy - size.h / 2, w: size.w, h: size.h };
  }

  function centreOf(rect) {
    return { cx: rect.x + rect.w / 2, cy: rect.y + rect.h / 2 };
  }

  function overlaps(a, b) {
    return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
  }

  function padBox(box, gap) {
    return { x: box.x - gap, y: box.y - gap, w: box.w + 2 * gap, h: box.h + 2 * gap };
  }

  function gridSteps(max) {
    const steps = [];
    for (let value = 0; value < max; value += GAP) steps.push(value);
    return [...steps, Math.max(0, max)];
  }

  function spotsFor(size, canvas) {
    return gridSteps(canvas.width - size.w).flatMap((x) => gridSteps(canvas.height - size.h).map((y) => ({ x, y, w: size.w, h: size.h })));
  }

  function nearestFree(base, obstacles, canvas) {
    const blocked = obstacles.map((box) => padBox(box, GAP));
    let best = null;
    let bestDistance = Infinity;
    spotsFor(base, canvas).forEach((spot) => {
      const distance = Math.hypot(spot.x - base.x, spot.y - base.y);
      if (distance >= bestDistance || blocked.some((box) => overlaps(spot, box))) return;
      best = spot;
      bestDistance = distance;
    });
    return best;
  }

  function directPlacements(cards, saved) {
    const direct = new Map();
    const used = new Set();
    cards.forEach((card, index) => {
      const hit = saved.ids.get(card.id);
      if (!hit) return;
      direct.set(index, hit);
      used.add(hit.key);
    });
    cards.forEach((card, index) => {
      const key = slotKey(card.slot, card.ordinal);
      const hit = saved.slots.get(key);
      if (direct.has(index) || !hit || used.has(key)) return;
      direct.set(index, hit);
      used.add(key);
    });
    return direct;
  }

  function ownerCentre(model, saved) {
    const { r } = model.owner;
    const hit = saved.ids.get(OWNER_ID) ?? saved.slots.get(slotKey(OWNER_ID, 0)) ?? model.owner;
    return { cx: clamp(hit.cx, r, model.canvas.width - r), cy: clamp(hit.cy, r, model.canvas.height - r) };
  }

  function ownerBox(owner, radius) {
    return { x: owner.cx - radius, y: owner.cy - radius, w: 2 * radius, h: 2 * radius };
  }

  function serverRect(card) {
    return { x: card.x, y: card.y, w: card.w, h: card.h };
  }

  function followParent(card, cards, rects) {
    const index = cards.findIndex((other) => other.id === card.parent);
    if (index === -1 || !rects[index]) return serverRect(card);
    const dx = rects[index].x - cards[index].x;
    const dy = rects[index].y - cards[index].y;
    return { x: card.x + dx, y: card.y + dy, w: card.w, h: card.h };
  }

  function placeCards(model, saved) {
    const { canvas, cards } = model;
    const owner = ownerCentre(model, saved);
    const direct = directPlacements(cards, saved);
    const rects = cards.map((card, index) => (direct.has(index) ? clampRect(rectAround(direct.get(index), card), canvas) : null));
    const obstacles = [ownerBox(owner, model.owner.r), ...rects.filter(Boolean)];
    const placed = cards.map((card, index) => {
      if (rects[index]) return rects[index];
      const base = clampRect(followParent(card, cards, rects), canvas);
      const blocked = obstacles.some((box) => overlaps(base, box));
      const spot = blocked ? nearestFree(base, obstacles, canvas) ?? base : base;
      obstacles.push(spot);
      return spot;
    });
    return { cards: placed, owner };
  }

  function edgePoint(node, towards) {
    const dx = towards.x - node.x;
    const dy = towards.y - node.y;
    if (dx === 0 && dy === 0) return { x: node.x, y: node.y };
    if (node.r) {
      const scale = node.r / Math.hypot(dx, dy);
      return { x: node.x + dx * scale, y: node.y + dy * scale };
    }
    let scale = Infinity;
    if (dx !== 0) scale = Math.min(scale, node.hw / Math.abs(dx));
    if (dy !== 0) scale = Math.min(scale, node.hh / Math.abs(dy));
    return { x: node.x + dx * scale, y: node.y + dy * scale };
  }

  function lineEnds(from, to) {
    return { start: edgePoint(from, to), end: edgePoint(to, from) };
  }

  function sparkAt(ends) {
    const length = Math.hypot(ends.end.x - ends.start.x, ends.end.y - ends.start.y);
    return {
      visible: length >= SPARK_MIN,
      x: (ends.start.x + ends.end.x) / 2,
      y: (ends.start.y + ends.end.y) / 2,
    };
  }

  function withOrdinals(cards) {
    const seen = new Map();
    return cards.map((card) => {
      const ordinal = seen.get(card.slot) ?? 0;
      seen.set(card.slot, ordinal + 1);
      return { ...card, ordinal };
    });
  }

  const api = {
    emptyShape,
    emptyStore,
    isText,
    isUnit,
    isIdEntry,
    isSlotEntry,
    cleanShape,
    parseStore,
    readStore,
    writeStore,
    hasEntries,
    anyEntries,
    slotKey,
    fractionOf,
    rememberPlacement,
    savedMaps,
    clamp,
    clampRect,
    rectAround,
    centreOf,
    overlaps,
    padBox,
    gridSteps,
    spotsFor,
    nearestFree,
    directPlacements,
    ownerCentre,
    ownerBox,
    serverRect,
    followParent,
    placeCards,
    edgePoint,
    lineEnds,
    sparkAt,
    withOrdinals,
  };
  root.QWRadarModel = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  }
})(globalThis);
