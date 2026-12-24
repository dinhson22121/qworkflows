import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const motion = require('../../internal/platform/web/assets/static/companion-motion.js');

const fixed = (value) => () => value;

describe('companion head gestures schedule', () => {
  test('waits 8 to 18 seconds between gestures when idle and 5 to 10 seconds while talking', () => {
    assert.equal(motion.gestureDelaySec(fixed(0), false), 8);
    assert.equal(motion.gestureDelaySec(fixed(0.999999), false) < 18.001, true);
    assert.equal(motion.gestureDelaySec(fixed(0), true), 5);
    assert.ok(Math.abs(motion.gestureDelaySec(fixed(0.5), true) - 7.5) < 1e-9);
  });

  test('picks a nod or a tilt from the injected random source', () => {
    assert.equal(motion.pickGesture(fixed(0.1)), 'nod');
    assert.equal(motion.pickGesture(fixed(0.9)), 'tilt');
  });

  test('schedules the first gesture and starts it when its time comes', () => {
    const state = motion.stepGesture(motion.initialGesture(), { nowSec: 0, random: fixed(0), talking: false, allowed: true });
    assert.equal(state.kind, null);
    assert.equal(state.nextAtSec, 8);
    const started = motion.stepGesture(state, { nowSec: 8, random: fixed(0), talking: false, allowed: true });
    assert.equal(started.kind, 'nod');
    assert.equal(started.startSec, 8);
    assert.equal(started.nextAtSec, 16);
  });

  test('never starts a gesture when paused or with reduced motion', () => {
    const state = motion.initialGesture();
    const later = motion.stepGesture(state, { nowSec: 100, random: fixed(0), talking: false, allowed: false });
    assert.equal(later.kind, null);
    assert.equal(later.nextAtSec, state.nextAtSec);
  });

  test('clears a finished gesture and keeps the pose bounded in between', () => {
    const started = { kind: 'tilt', startSec: 2, nextAtSec: 20 };
    assert.equal(motion.stepGesture(started, { nowSec: 2.5, random: fixed(0), talking: false, allowed: true }).kind, 'tilt');
    assert.equal(motion.stepGesture(started, { nowSec: 3.5, random: fixed(0), talking: false, allowed: true }).kind, null);
    const mid = motion.gesturePoseAt(started, 2.5);
    assert.ok(mid.roll > 0.05 && mid.roll <= 0.08);
    assert.deepEqual(motion.gesturePoseAt(started, 9), { pitch: 0, roll: 0 });
  });

  test('nod tilts the head forward and tilt leans it sideways', () => {
    const nod = motion.gesturePoseAt({ kind: 'nod', startSec: 0 }, 0.45);
    assert.ok(nod.pitch > 0.05 && nod.roll === 0);
    const tilt = motion.gesturePoseAt({ kind: 'tilt', startSec: 0 }, 0.45);
    assert.ok(tilt.roll > 0.05 && tilt.pitch === 0);
  });
});
