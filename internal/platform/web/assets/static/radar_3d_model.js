(function (root) {
  const STORAGE_KEY = 'qw_radar_3d_angle';
  const DEFAULT_YAW = -24;
  const DEFAULT_TILT = 48;
  const MIN_TILT = 35;
  const MAX_TILT = 65;
  const MIN_SCALE = 0.8;
  const MAX_SCALE = 1.1;
  const CAMERA_DIST = 1800;
  const LEAD_HEIGHT = 56;
  const SUBAGENT_HEIGHT = 20;
  const STAGE_PAD = 10;
  const CARD_GAP = 6;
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

  function stageSize(canvas, cardCount) {
    if (cardCount <= 3) return { width: Math.max(canvas.width, 540), height: Math.max(canvas.height, 480) };
    if (cardCount <= 8) return { width: Math.max(canvas.width, 720), height: Math.max(canvas.height, 580) };
    return { width: Math.max(canvas.width, 780), height: Math.max(canvas.height, 640) };
  }

  function ringPoints(center, radius, camera, steps = RING_STEPS) {
    const points = [];
    for (let i = 0; i < steps; i += 1) {
      const a = (i / steps) * Math.PI * 2;
      points.push(projectPoint({ x: center.x + radius * Math.cos(a), y: center.y + radius * Math.sin(a), z: 0 }, camera));
    }
    return points;
  }

  function emptyBounds() {
    return { minX: Infinity, minY: Infinity, maxX: -Infinity, maxY: -Infinity };
  }

  function includeBox(bounds, x, y, hw, hh) {
    bounds.minX = Math.min(bounds.minX, x - hw);
    bounds.minY = Math.min(bounds.minY, y - hh);
    bounds.maxX = Math.max(bounds.maxX, x + hw);
    bounds.maxY = Math.max(bounds.maxY, y + hh);
  }

  function computeFit(bounds, viewBox, pad = STAGE_PAD) {
    const spanX = Math.max(1, bounds.maxX - bounds.minX);
    const spanY = Math.max(1, bounds.maxY - bounds.minY);
    const availW = Math.max(1, viewBox.width - pad * 2);
    const availH = Math.max(1, viewBox.height - pad * 2);
    const scale = Math.min(availW / spanX, availH / spanY, 1.25);
    const midX = (bounds.minX + bounds.maxX) / 2;
    const midY = (bounds.minY + bounds.maxY) / 2;
    return { scale, tx: viewBox.width / 2 - midX * scale, ty: viewBox.height / 2 - midY * scale };
  }

  function applyFit(point, fit) {
    return { x: point.x * fit.scale + fit.tx, y: point.y * fit.scale + fit.ty };
  }

  function cardScale(rawScale, fitScale, viewBox, card) {
    const base = clamp(rawScale, MIN_SCALE, MAX_SCALE);
    const maxW = (viewBox.width - STAGE_PAD * 2) / Math.max(1, card.w);
    const maxH = (viewBox.height - STAGE_PAD * 2) / Math.max(1, card.h);
    const limit = Math.min(maxW, maxH);
    if (limit < MIN_SCALE) return Math.max(0.25, limit);
    return clamp(base * Math.min(1, fitScale), MIN_SCALE, Math.min(MAX_SCALE, limit));
  }

  function clampCardBox(item, viewBox) {
    const hw = item.bw / 2;
    const hh = item.bh / 2;
    item.x = clamp(item.x, STAGE_PAD + hw, viewBox.width - STAGE_PAD - hw);
    item.y = clamp(item.y, STAGE_PAD + hh, viewBox.height - STAGE_PAD - hh);
  }

  function nudgePair(a, b, viewBox) {
    const ox = (a.bw + b.bw) / 2 + CARD_GAP - Math.abs(b.x - a.x);
    const oy = (a.bh + b.bh) / 2 + CARD_GAP - Math.abs(b.y - a.y);
    if (ox <= 0 || oy <= 0) return false;
    const prevAx = a.x;
    const prevAy = a.y;
    const prevBx = b.x;
    const prevBy = b.y;
    const moveY = () => {
      const dir = b.y >= a.y ? 1 : -1;
      a.y -= (oy / 2) * dir;
      b.y += (oy / 2) * dir;
    };
    const moveX = () => {
      const dir = b.x >= a.x ? 1 : -1;
      a.x -= (ox / 2) * dir;
      b.x += (ox / 2) * dir;
    };
    if (oy <= ox * 1.15) moveY();
    else moveX();
    clampCardBox(a, viewBox);
    clampCardBox(b, viewBox);
    const stillX = (a.bw + b.bw) / 2 + CARD_GAP - Math.abs(b.x - a.x);
    const stillY = (a.bh + b.bh) / 2 + CARD_GAP - Math.abs(b.y - a.y);
    if (stillX > 0.5 && stillY > 0.5) {
      a.x = prevAx;
      a.y = prevAy;
      b.x = prevBx;
      b.y = prevBy;
      if (oy <= ox * 1.15) moveX();
      else moveY();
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
        if (pass < RESOLVE_PASSES - 6 && nudgeFromOwner(items[i], owner, viewBox)) moved = true;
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

  function sceneBounds(raw, ownerR) {
    const bounds = emptyBounds();
    raw.rings.forEach((pts) => pts.forEach((p) => includeBox(bounds, p.x, p.y, 2, 2)));
    includeBox(bounds, raw.owner.x, raw.owner.y, ownerR * raw.owner.scale, ownerR * raw.owner.scale);
    raw.cards.forEach((item) => {
      const s = item.top.scale;
      includeBox(bounds, item.foot.x, item.foot.y, 8, 5);
      includeBox(bounds, item.top.x, item.top.y, (item.card.w * s) / 2, (item.card.h * s) / 2);
    });
    return bounds;
  }

  function buildCards(raw, fit, owner, viewBox) {
    const items = raw.cards.map((item) => {
      const foot = applyFit(item.foot, fit);
      const top = applyFit(item.top, fit);
      const scale = cardScale(item.top.rawScale, fit.scale, viewBox, item.card);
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
    resolveOverlaps(items, owner, viewBox);
    return items.map((item) => ({
      ...item,
      left: item.x - item.bw / 2,
      top: item.y - item.bh / 2,
      stemX: item.x,
      stemY: item.y + item.bh / 2,
    }));
  }

  function projectScene(scene, angle) {
    const viewBox = scene.viewBox ?? scene.canvas;
    const center = { x: scene.canvas.width / 2, y: scene.canvas.height / 2 };
    const camera = makeCamera(center, angle);
    const raw = rawScene(scene, camera);
    const fit = computeFit(sceneBounds(raw, scene.owner.r), viewBox);
    const rings = raw.rings.map((pts) => pts.map((p) => applyFit(p, fit)));
    const spokes = raw.spokes.map((s) => ({ start: applyFit(s.start, fit), end: applyFit(s.end, fit) }));
    const ownerPos = applyFit(raw.owner, fit);
    const ownerR = scene.owner.r * clamp(raw.owner.scale * Math.min(1, fit.scale), 0.72, 1.05);
    const owner = {
      x: clamp(ownerPos.x, STAGE_PAD + ownerR, viewBox.width - STAGE_PAD - ownerR),
      y: clamp(ownerPos.y, STAGE_PAD + ownerR, viewBox.height - STAGE_PAD - ownerR),
      r: ownerR,
      scale: ownerR / Math.max(1, scene.owner.r),
      depth: raw.owner.depth,
    };
    const cards = buildCards(raw, fit, owner, viewBox);
    const order = [...cards].sort((a, b) => a.depth - b.depth).map((c) => c.id);
    return { viewBox, camera, fit, rings, spokes, owner, cards, order };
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
    ringPoints,
    ringPath,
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
