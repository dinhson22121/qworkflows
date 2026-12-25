import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const motion = require('../../internal/platform/web/assets/static/companion-motion.js');

const fixed = (value) => () => value;

describe('pointer look', () => {
  const rect = { left: 100, top: 50, width: 200, height: 300 };
  const centre = { x: 200, y: 200 };
  const LIMIT = 15 * Math.PI / 180;

  test('turns toward a pointer on either side, at most 15 degrees', () => {
    const right = motion.pointerTarget({ x: 10000, y: centre.y }, rect);
    assert.ok(Math.abs(right.yaw - LIMIT) < 1e-9);
    assert.ok(Math.abs(motion.pointerTarget({ x: -10000, y: centre.y }, rect).yaw + LIMIT) < 1e-9);
    assert.equal(motion.pointerTarget(centre, rect).yaw, 0);
  });

  test('looks up when the pointer is above the stage and down when below', () => {
    assert.ok(motion.pointerTarget({ x: centre.x, y: -10000 }, rect).pitch > 0);
    assert.ok(motion.pointerTarget({ x: centre.x, y: 10000 }, rect).pitch < 0);
  });

  test('eases toward the pointer and back to the front after three seconds without movement', () => {
    let state = motion.initialLook();
    state = motion.stepLook(state, { nowSec: 0, dtSec: 0.1, point: { x: 10000, y: centre.y }, rect, allowed: true });
    assert.equal(motion.lookMoving(state), true);
    for (let i = 1; i <= 10; i++) state = motion.stepLook(state, { nowSec: i * 0.1, dtSec: 0.1, point: null, rect, allowed: true });
    assert.ok(state.yaw > 0.1 && state.yaw < LIMIT + 1e-9);
    for (let i = 11; i <= 80; i++) state = motion.stepLook(state, { nowSec: i * 0.1, dtSec: 0.1, point: null, rect, allowed: true });
    assert.ok(Math.abs(state.yaw) < 0.001);
    assert.equal(motion.lookMoving(state), false);
  });

  test('stays off when not allowed (paused or reduced motion)', () => {
    let state = motion.initialLook();
    state = motion.stepLook(state, { nowSec: 0, dtSec: 0.1, point: { x: 10000, y: centre.y }, rect, allowed: true });
    const later = motion.stepLook(state, { nowSec: 0.2, dtSec: 0.1, point: { x: 10000, y: centre.y }, rect, allowed: false });
    assert.equal(later.targetYaw, 0);
  });

  test('turns the head a little of the way toward the look, pitching up for a pointer above', () => {
    const offset = motion.headOffset({ yaw: 0.2, pitch: 0.1 });
    assert.ok(Math.abs(offset.yaw - 0.07) < 1e-9);
    assert.ok(Math.abs(offset.pitch + 0.035) < 1e-9);
  });

  test('registers its pointer listener as passive', () => {
    assert.deepEqual(motion.LOOK_LISTENER_OPTIONS, { passive: true });
  });
});

describe('companion pointer on a stage without a size', () => {
  const empty = { left: 0, top: 0, width: 0, height: 0 };

  test('looks straight ahead', () => {
    for (const rect of [empty, { ...empty, width: 200 }, { ...empty, height: 200 }]) {
      assert.deepEqual(motion.pointerTarget({ x: 0, y: 0 }, rect), { yaw: 0, pitch: 0 });
    }
  });

  test('keeps the look finite', () => {
    const look = motion.stepLook(motion.initialLook(), { nowSec: 1, dtSec: 0.1, point: { x: 0, y: 0 }, rect: empty, allowed: true });
    assert.ok(Number.isFinite(look.yaw) && Number.isFinite(look.pitch));
  });
});
