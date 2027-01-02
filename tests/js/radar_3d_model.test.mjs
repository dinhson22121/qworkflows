import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const model = require('../../internal/platform/web/assets/static/radar_3d_model.js');

function makeScene(leadCount, subCount, canvas = { width: 480, height: 594 }) {
  const cx = canvas.width / 2;
  const cy = canvas.height / 2;
  const cardW = leadCount <= 1 && subCount === 0 ? 228 : 136;
  const cardH = leadCount <= 1 && subCount === 0 ? 104 : 78;
  const cards = [];
  for (let i = 0; i < leadCount; i += 1) {
    const a = (i / Math.max(1, leadCount)) * Math.PI * 2;
    const r = 135;
    cards.push({
      id: `lead-${i}`,
      x: cx + Math.cos(a) * r - cardW / 2,
      y: cy + Math.sin(a) * r - cardH / 2,
      w: cardW,
      h: cardH,
      isLead: true,
    });
  }
  for (let j = 0; j < subCount; j += 1) {
    const a = ((j + 0.5) / Math.max(1, subCount)) * Math.PI * 2;
    const r = 210;
    cards.push({
      id: `sub-${j}`,
      x: cx + Math.cos(a) * r - cardW / 2,
      y: cy + Math.sin(a) * r - cardH / 2,
      w: cardW,
      h: cardH,
      isLead: false,
    });
  }
  const viewBox = model.stageSize(canvas, cards.length);
  return {
    canvas,
    viewBox,
    ringCenter: { x: cx, y: cy },
    rings: [72, 130, 190, 250],
    spokes: [0, 1, 2, 3].map((k) => {
      const a = (k * Math.PI) / 2;
      return { x1: cx + 40 * Math.cos(a), y1: cy + 40 * Math.sin(a), x2: cx + 250 * Math.cos(a), y2: cy + 250 * Math.sin(a) };
    }),
    owner: { cx, cy, r: 40 },
    cards,
  };
}

describe('tilt limits and angle storage', () => {
  test('clamps tilt between 35 and 65 degrees and normalizes yaw', () => {
    assert.equal(model.clampTilt(10), 35);
    assert.equal(model.clampTilt(35), 35);
    assert.equal(model.clampTilt(50), 50);
    assert.equal(model.clampTilt(90), 65);
    assert.equal(model.normalizeYaw(540), 180);
    assert.equal(model.normalizeYaw(-190), 170);
  });

  test('round-trips angle through storage and survives throwing storage', () => {
    const map = new Map();
    const storage = { getItem: (k) => map.get(k) ?? null, setItem: (k, v) => map.set(k, v) };
    assert.equal(model.writeAngle(storage, { yaw: 42, tilt: 80 }), true);
    assert.deepEqual(model.readAngle(storage), { yaw: 42, tilt: 65 });
    const broken = {
      getItem() { throw new Error('denied'); },
      setItem() { throw new Error('denied'); },
    };
    assert.deepEqual(model.readAngle(broken), model.defaultAngle());
    assert.equal(model.writeAngle(broken, { yaw: 10, tilt: 45 }), false);
  });
});

describe('projection and round trip', () => {
  test('projects elevated points above the ground plane and preserves depth order', () => {
    const cam = model.makeCamera({ x: 240, y: 250 }, { yaw: 0, tilt: 48 });
    const ground = model.projectPoint({ x: 240, y: 250, z: 0 }, cam);
    const sub = model.projectPoint({ x: 240, y: 250, z: model.SUBAGENT_HEIGHT }, cam);
    const lead = model.projectPoint({ x: 240, y: 250, z: model.LEAD_HEIGHT }, cam);
    assert.ok(lead.y < sub.y && sub.y < ground.y);
    const front = model.projectPoint({ x: 240, y: 400, z: model.LEAD_HEIGHT }, cam);
    const back = model.projectPoint({ x: 240, y: 100, z: model.LEAD_HEIGHT }, cam);
    assert.ok(front.depth > back.depth);
    assert.ok(front.scale >= back.scale);
    assert.ok(front.scale >= model.MIN_SCALE && front.scale <= model.MAX_SCALE);
    assert.ok(back.scale >= model.MIN_SCALE && back.scale <= model.MAX_SCALE);
  });

  test('unprojectPoint inverts projectPoint across yaws, tilts, and heights', () => {
    const center = { x: 240, y: 297 };
    for (const yaw of [-135, -24, 0, 60, 145]) {
      for (const tilt of [35, 48, 65]) {
        const cam = model.makeCamera(center, { yaw, tilt });
        for (const pt of [
          { x: 100, y: 120, z: 0 },
          { x: 380, y: 420, z: model.SUBAGENT_HEIGHT },
          { x: 240, y: 160, z: model.LEAD_HEIGHT },
        ]) {
          const projected = model.projectPoint(pt, cam);
          const back = model.unprojectPoint(projected, pt.z, cam);
          assert.ok(Math.abs(back.x - pt.x) < 1e-6);
          assert.ok(Math.abs(back.y - pt.y) < 1e-6);
          assert.equal(back.z, pt.z);
        }
      }
    }
  });
});

describe('depth order and viewBox bounds', () => {
  test('orders cards from farthest to nearest depth', () => {
    const scene = makeScene(3, 4);
    const out = model.projectScene(scene, { yaw: 20, tilt: 50 });
    const byId = new Map(out.cards.map((c) => [c.id, c]));
    for (let i = 1; i < out.order.length; i += 1) {
      assert.ok(byId.get(out.order[i - 1]).depth <= byId.get(out.order[i]).depth);
    }
  });

  for (const [label, leads, subs] of [
    ['1 lead, 0 subagents', 1, 0],
    ['3 leads, 4 subagents', 3, 4],
    ['10 leads, 12 subagents', 10, 12],
  ]) {
    test(`keeps every card, owner, and ring inside viewBox for ${label} at 12 yaw angles`, () => {
      const scene = makeScene(leads, subs);
      for (let step = 0; step < 12; step += 1) {
        const yaw = -180 + step * 30;
        for (const tilt of [35, 48, 65]) {
          const out = model.projectScene(scene, { yaw, tilt });
          const { width, height } = out.viewBox;
          assert.ok(out.owner.x - out.owner.r >= 0 && out.owner.x + out.owner.r <= width);
          assert.ok(out.owner.y - out.owner.r >= 0 && out.owner.y + out.owner.r <= height);
          for (const card of out.cards) {
            assert.ok(card.left >= 0 && card.left + card.bw <= width + 0.01);
            assert.ok(card.top >= 0 && card.top + card.bh <= height + 0.01);
            assert.ok(card.footX >= 0 && card.footX <= width);
            assert.ok(card.footY >= 0 && card.footY <= height);
          }
          for (const ring of out.rings) {
            for (const pt of ring) {
              assert.ok(pt.x >= -1 && pt.x <= width + 1);
              assert.ok(pt.y >= -1 && pt.y <= height + 1);
            }
          }
        }
      }
    });
  }
});
