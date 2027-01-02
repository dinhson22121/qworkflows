(function (root) {
  const STORAGE_KEY = 'qw_radar_3d_angle';
  const DEFAULT_YAW = -24;
  const DEFAULT_TILT = 48;
  const MIN_TILT = 35;
  const MAX_TILT = 65;
  const MIN_SCALE = 0.84;
  const MIN_SCALE_SPARSE = 0.92;
  const MAX_SCALE = 1.08;
  const CAMERA_DIST = 1800;
  const LEAD_HEIGHT = 64;
  const SUBAGENT_HEIGHT = 22;
  const STAGE_PAD = 6;
  const CARD_GAP = 4;
  const RING_STEPS = 48;
  const RESOLVE_PASSES = 36;
  const SPARK_MIN = 36;
  const DEG = Math.PI / 180;

  function clamp(value, low, high) {
    return Math.min(Math.max(value, low), Math.max(low, high));
  }

  function normalizeYaw(yaw) {
    if (!Number.isFinite(yaw)) return DEFAULT_YAW;
    const wrapped = ((yaw + 180) % 360 + 360) % 360 - 180;
    return wrapped === -180 ? 180 : wrapped;
  }

  function clampTilt(tilt) {
    if (!Number.isFinite(tilt)) return DEFAULT_TILT;
    return clamp(tilt, MIN_TILT, MAX_TILT);
  }

  function defaultAngle() {
    return { yaw: DEFAULT_YAW, tilt: DEFAULT_TILT };
  }

  function sanitizeAngle(angle) {
    if (!angle || typeof angle !== 'object') return defaultAngle();
    return {
      yaw: normalizeYaw(Number(angle.yaw)),
      tilt: clampTilt(Number(angle.tilt)),
    };
  }

  function isDefaultAngle(angle) {
    const clean = sanitizeAngle(angle);
    return Math.abs(clean.yaw - DEFAULT_YAW) < 0.01 && Math.abs(clean.tilt - DEFAULT_TILT) < 0.01;
  }

  function readAngle(storage) {
    try {
      const raw = storage?.getItem?.(STORAGE_KEY);
      return raw ? sanitizeAngle(JSON.parse(raw)) : defaultAngle();
    } catch {
      return defaultAngle();
    }
  }

  function writeAngle(storage, angle) {
    try {
      storage?.setItem?.(STORAGE_KEY, JSON.stringify(sanitizeAngle(angle)));
      return true;
    } catch {
      return false;
    }
  }

  function makeCamera(center, angle, dist = CAMERA_DIST) {
    const clean = sanitizeAngle(angle);
    const radYaw = clean.yaw * DEG;
    const radTilt = clean.tilt * DEG;
    return {
      cx: center.x,
      cy: center.y,
      yaw: clean.yaw,
      tilt: clean.tilt,
      cosY: Math.cos(radYaw),
      sinY: Math.sin(radYaw),
      cosT: Math.cos(radTilt),
      sinT: Math.sin(radTilt),
      dist,
    };
  }

  function projectPoint(point, camera) {
    const px = point.x - camera.cx;
    const py = point.y - camera.cy;
    const z = point.z ?? 0;
    const rx = px * camera.cosY - py * camera.sinY;
    const ry = px * camera.sinY + py * camera.cosY;
    const depth = ry * camera.sinT - z * camera.cosT;
    const rawScale = camera.dist / Math.max(120, camera.dist - depth);
    const x = camera.cx + rx * rawScale;
    const y = camera.cy + (ry * camera.cosT - z * camera.sinT) * rawScale;
    return { x, y, depth, rawScale, scale: clamp(rawScale, MIN_SCALE, MAX_SCALE) };
  }

  function unprojectPoint(screen, z, camera) {
    const sx = screen.x - camera.cx;
    const sy = screen.y - camera.cy;
    const denom = camera.dist * camera.cosT + sy * camera.sinT;
    const ry = (sy * (camera.dist + z * camera.cosT) + camera.dist * z * camera.sinT) / denom;
    const depth = ry * camera.sinT - z * camera.cosT;
    const rawScale = camera.dist / (camera.dist - depth);
    const rx = sx / rawScale;
    const px = rx * camera.cosY + ry * camera.sinY;
    const py = -rx * camera.sinY + ry * camera.cosY;
    return { x: px + camera.cx, y: py + camera.cy, z };
  }

  function stageSize(canvas) {
    return { width: canvas.width, height: canvas.height };
  }

  function minCardScale(cardCount) {
    return cardCount <= 8 ? MIN_SCALE_SPARSE : MIN_SCALE;
  }

  function ringPoints(center, radius, camera, steps = RING_STEPS) {
    const points = [];
    for (let i = 0; i < steps; i += 1) {
      const a = (i / steps) * Math.PI * 2;
      points.push(projectPoint({ x: center.x + radius * Math.cos(a), y: center.y + radius * Math.sin(a), z: 0 }, camera));
    }
    return points;
  }

  function radialFit(scene, camera, viewBox) {
    const cx = scene.canvas.width / 2;
    const cy = scene.canvas.height / 2;
    const minS = minCardScale(scene.cards.length);
    let maxR = Math.max(1, scene.owner.r);
    let maxHW = scene.owner.r;
    let maxHH = scene.owner.r;
    let maxLift = 0;
    scene.cards.forEach((card) => {
      const r = Math.hypot(card.x + card.w / 2 - cx, card.y + card.h / 2 - cy);
      const z = card.z ?? (card.isLead ? LEAD_HEIGHT : SUBAGENT_HEIGHT);
      maxR = Math.max(maxR, r);
      maxHW = Math.max(maxHW, (card.w * MAX_SCALE) / 2);
      maxHH = Math.max(maxHH, (card.h * MAX_SCALE) / 2);
      maxLift = Math.max(maxLift, z * camera.sinT);
    });
    const availX = Math.max(20, viewBox.width / 2 - STAGE_PAD - maxHW * 0.92);
    const availY = Math.max(20, viewBox.height / 2 - STAGE_PAD - maxHH * 0.92);
    const spreadX = availX / Math.max(1, maxR * 1.06);
    const spreadY = availY / Math.max(1, maxR * camera.cosT * 1.06 + maxLift * 0.5);
    const scale = clamp(Math.min(spreadX, spreadY), 0.52, 1.15);
    const ty = viewBox.height / 2 - cy * scale + maxLift * scale * 0.35;
    return { scale, minS, tx: viewBox.width / 2 - cx * scale, ty };
  }

  function applyFit(point, fit) {
    return { x: point.x * fit.scale + fit.tx, y: point.y * fit.scale + fit.ty };
  }

  function cardScale(rawScale, minS, viewBox, card) {
    const maxW = (viewBox.width - STAGE_PAD * 2) / Math.max(1, card.w);
    const maxH = (viewBox.height - STAGE_PAD * 2) / Math.max(1, card.h);
    const limit = Math.min(maxW, maxH);
    if (limit < minS) return Math.max(0.25, limit);
    return clamp(rawScale, minS, Math.min(MAX_SCALE, limit));
  }

  function clampCardBox(item, viewBox) {
    const hw = item.bw / 2;
    const hh = item.bh / 2;
    item.x = clamp(item.x, STAGE_PAD + hw, viewBox.width - STAGE_PAD - hw);
    item.y = clamp(item.y, STAGE_PAD + hh, viewBox.height - STAGE_PAD - hh);
  }

  function nudgeAxis(a, b, ox, oy, vertical) {
    if (vertical) {
      const dir = b.y >= a.y ? 1 : -1;
      a.y -= (oy / 2) * dir;
      b.y += (oy / 2) * dir;
      return;
    }
    const dir = b.x >= a.x ? 1 : -1;
    a.x -= (ox / 2) * dir;
    b.x += (ox / 2) * dir;
  }

  function nudgePair(a, b, viewBox) {
    const ox = (a.bw + b.bw) / 2 + CARD_GAP - Math.abs(b.x - a.x);
    const oy = (a.bh + b.bh) / 2 + CARD_GAP - Math.abs(b.y - a.y);
    if (ox <= 0 || oy <= 0) return false;
    const snap = [a.x, a.y, b.x, b.y];
    const preferY = oy <= ox * 1.15;
    nudgeAxis(a, b, ox, oy, preferY);
    clampCardBox(a, viewBox);
    clampCardBox(b, viewBox);
    const stillX = (a.bw + b.bw) / 2 + CARD_GAP - Math.abs(b.x - a.x);
    const stillY = (a.bh + b.bh) / 2 + CARD_GAP - Math.abs(b.y - a.y);
    if (stillX > 0.5 && stillY > 0.5) {
      [a.x, a.y, b.x, b.y] = snap;
      nudgeAxis(a, b, ox, oy, !preferY);
      clampCardBox(a, viewBox);
      clampCardBox(b, viewBox);
    }
    return true;
  }

  function nudgeFromOwner(item, owner, viewBox) {
    const pad = owner.r + CARD_GAP;
    const ox = item.bw / 2 + pad - Math.abs(item.x - owner.x);
    const oy = item.bh / 2 + pad - Math.abs(item.y - owner.y);
    if (ox <= 0 || oy <= 0) return false;
    if (oy <= ox) item.y += (item.y >= owner.y ? 1 : -1) * oy;
    else item.x += (item.x >= owner.x ? 1 : -1) * ox;
    clampCardBox(item, viewBox);
    return true;
  }

  function resolveOverlaps(items, owner, viewBox) {
    for (let pass = 0; pass < RESOLVE_PASSES; pass += 1) {
      let moved = false;
      for (let i = 0; i < items.length; i += 1) {
        if (items[i].hidden) continue;
        if (pass < RESOLVE_PASSES - 8 && nudgeFromOwner(items[i], owner, viewBox)) moved = true;
        for (let j = i + 1; j < items.length; j += 1) {
          if (items[j].hidden) continue;
          if (nudgePair(items[i], items[j], viewBox)) moved = true;
        }
      }
      if (!moved) break;
    }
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

  function rawScene(scene, camera) {
    const center = { x: scene.canvas.width / 2, y: scene.canvas.height / 2 };
    const ringCenter = scene.ringCenter ?? center;
    const rings = (scene.rings ?? []).map((r) => ringPoints(ringCenter, r, camera));
    const spokes = (scene.spokes ?? []).map((s) => ({
      start: projectPoint({ x: s.x1, y: s.y1, z: 0 }, camera),
      end: projectPoint({ x: s.x2, y: s.y2, z: 0 }, camera),
    }));
    const owner = projectPoint({ x: scene.owner.cx, y: scene.owner.cy, z: 0 }, camera);
    const cards = scene.cards.map((card) => {
      const z = card.z ?? (card.isLead ? LEAD_HEIGHT : SUBAGENT_HEIGHT);
      const cx = card.x + card.w / 2;
      const cy = card.y + card.h / 2;
      return {
        card,
        z,
        foot: projectPoint({ x: cx, y: cy, z: 0 }, camera),
        top: projectPoint({ x: cx, y: cy, z }, camera),
      };
    });
    return { rings, spokes, owner, cards };
  }

  function finalizeCard(item) {
    return {
      ...item,
      left: item.x - item.bw / 2,
      top: item.y - item.bh / 2,
      stemX: item.x,
      stemY: item.y + item.bh / 2,
    };
  }

  function buildCards(raw, fit, owner, viewBox, resolve) {
    const items = raw.cards.map((item) => {
      const foot = applyFit(item.foot, fit);
      const top = applyFit(item.top, fit);
      const scale = cardScale(item.top.rawScale, fit.minS, viewBox, item.card);
      const bw = item.card.w * scale;
      const bh = item.card.h * scale;
      const placed = {
        id: item.card.id,
        isLead: Boolean(item.card.isLead),
        hidden: Boolean(item.card.hidden),
        w: item.card.w,
        h: item.card.h,
        bw,
        bh,
        scale,
        depth: item.top.depth,
        x: top.x,
        y: top.y,
        footX: clamp(foot.x, STAGE_PAD, viewBox.width - STAGE_PAD),
        footY: clamp(foot.y, STAGE_PAD, viewBox.height - STAGE_PAD),
      };
      clampCardBox(placed, viewBox);
      return placed;
    });
    if (resolve) resolveOverlaps(items, owner, viewBox);
    return items.map(finalizeCard);
  }

  function easeOutCubic(t) {
    const u = clamp(t, 0, 1);
    return 1 - (1 - u) ** 3;
  }

  function blendCards(pureCards, resolvedCards, factor) {
    const t = clamp(factor, 0, 1);
    if (t <= 0) return pureCards;
    if (t >= 1) return resolvedCards;
    return pureCards.map((pure, index) => {
      const target = resolvedCards[index] ?? pure;
      const x = pure.x + (target.x - pure.x) * t;
      const y = pure.y + (target.y - pure.y) * t;
      return finalizeCard({ ...pure, x, y });
    });
  }

  function applyOffsets(pureCards, offsets, factor, viewBox) {
    const t = clamp(factor, 0, 1);
    if (t <= 0 || !offsets) return pureCards;
    return pureCards.map((pure) => {
      const off = offsets.get(pure.id);
      if (!off) return pure;
      const placed = { ...pure, x: pure.x + off.dx * t, y: pure.y + off.dy * t };
      clampCardBox(placed, viewBox);
      return finalizeCard(placed);
    });
  }

  function offsetMap(pureCards, shownCards) {
    const map = new Map();
    let maxDist = 0;
    pureCards.forEach((pure, index) => {
      const shown = shownCards[index] ?? pure;
      const dx = shown.x - pure.x;
      const dy = shown.y - pure.y;
      maxDist = Math.max(maxDist, Math.hypot(dx, dy));
      map.set(pure.id, { dx, dy });
    });
    return { map, maxDist };
  }

  function projectScene(scene, angle, options = {}) {
    const resolve = options.resolve ?? true;
    const blend = options.blend ?? (resolve ? 1 : 0);
    const offsets = options.offsets ?? null;
    const viewBox = scene.viewBox ?? stageSize(scene.canvas);
    const center = { x: scene.canvas.width / 2, y: scene.canvas.height / 2 };
    const camera = makeCamera(center, angle);
    const raw = rawScene(scene, camera);
    const fit = radialFit(scene, camera, viewBox);
    const rings = raw.rings.map((pts) => pts.map((p) => applyFit(p, fit)));
    const spokes = raw.spokes.map((s) => ({ start: applyFit(s.start, fit), end: applyFit(s.end, fit) }));
    const ownerPos = applyFit(raw.owner, fit);
    const ownerR = scene.owner.r * clamp(raw.owner.scale * Math.min(1, fit.scale), 0.72, 1.0);
    const owner = {
      x: clamp(ownerPos.x, STAGE_PAD + ownerR, viewBox.width - STAGE_PAD - ownerR),
      y: clamp(ownerPos.y, STAGE_PAD + ownerR, viewBox.height - STAGE_PAD - ownerR),
      r: ownerR,
      scale: ownerR / Math.max(1, scene.owner.r),
      depth: raw.owner.depth,
    };
    const pureCards = buildCards(raw, fit, owner, viewBox, false);
    const cards = blend <= 0
      ? pureCards
      : offsets
        ? applyOffsets(pureCards, offsets, blend, viewBox)
        : blendCards(pureCards, buildCards(raw, fit, owner, viewBox, true), blend);
    const order = [...cards].sort((a, b) => a.depth - b.depth).map((c) => c.id);
    return { viewBox, camera, fit, rings, spokes, owner, pureCards, cards, order };
  }

  function ringPath(points) {
    if (!points.length) return '';
    const head = `M${round(points[0].x)} ${round(points[0].y)}`;
    const rest = points.slice(1).map((p) => `L${round(p.x)} ${round(p.y)}`).join('');
    return `${head}${rest}Z`;
  }

  function round(value) {
    return Math.round(value * 100) / 100;
  }

  const api = {
    STORAGE_KEY,
    DEFAULT_YAW,
    DEFAULT_TILT,
    MIN_TILT,
    MAX_TILT,
    MIN_SCALE,
    MIN_SCALE_SPARSE,
    MAX_SCALE,
    LEAD_HEIGHT,
    SUBAGENT_HEIGHT,
    STAGE_PAD,
    clamp,
    normalizeYaw,
    clampTilt,
    defaultAngle,
    sanitizeAngle,
    isDefaultAngle,
    readAngle,
    writeAngle,
    makeCamera,
    projectPoint,
    unprojectPoint,
    stageSize,
    minCardScale,
    ringPoints,
    ringPath,
    easeOutCubic,
    blendCards,
    applyOffsets,
    offsetMap,
    edgePoint,
    lineEnds,
    sparkAt,
    projectScene,
  };
  root.QWRadar3DModel = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  }
})(globalThis);
