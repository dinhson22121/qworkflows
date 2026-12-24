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

describe('pebble pose by situation', () => {
  const at = (state, elapsedSec, sinceChangeSec = elapsedSec) => motion.computePebblePose(state, elapsedSec, sinceChangeSec);

  test('wobbles sideways while working at 20 fps', () => {
    const tilts = [0, 0.4, 0.8, 1.2].map((t) => at('working', t).tilt);
    assert.ok(new Set(tilts.map((v) => v.toFixed(3))).size > 1);
    assert.ok(tilts.every((v) => Math.abs(v) <= 0.12));
    assert.equal(at('working', 0.3).fps, 20);
    assert.equal(at('working', 0.3).lift, 0);
  });

  test('hops about every two seconds while waiting and rests between hops', () => {
    assert.ok(at('waiting', 0.25).lift > 0);
    assert.equal(at('waiting', 0.25).fps, 30);
    assert.equal(at('waiting', 1.0).lift, 0);
    assert.equal(at('waiting', 1.0).fps, 12);
    assert.ok(at('waiting', 2.25).lift > 0);
  });

  test('makes three happy hops after finishing, then rests', () => {
    assert.ok(at('finished', 0.2, 0.2).lift > 0);
    assert.ok(at('finished', 0.9, 0.9).lift > 0);
    assert.ok(at('finished', 1.6, 1.6).lift > 0);
    assert.equal(at('finished', 2.4, 2.4).lift, 0);
    assert.equal(at('finished', 2.4, 2.4).fps, 12);
    assert.equal(at('finished', 2.4, 2.4).eyeOpen > 0.5, true);
  });

  test('sleeps with closed eyes and slow breathing while idle', () => {
    for (const t of [0, 1.3, 2.7, 5.1]) {
      assert.equal(at('idle', t).eyeOpen, 0);
      assert.equal(at('idle', t).fps, 12);
    }
    const squashes = [0, 1, 2, 3].map((t) => at('idle', t).squash);
    assert.ok(new Set(squashes.map((v) => v.toFixed(4))).size > 1);
    assert.ok(squashes.every((v) => Math.abs(v - 1) <= 0.04));
  });

  test('treats an unknown situation as idle', () => {
    assert.deepEqual(at('mystery', 3.3), at('idle', 3.3));
  });

  test('blinks while awake, with eyes open most of the time', () => {
    const samples = Array.from({ length: 76 }, (_, i) => at('working', i * 0.05).eyeOpen);
    assert.ok(Math.min(...samples) < 0.1);
    assert.ok(samples.filter((v) => v > 0.9).length > samples.length * 0.9);
  });

  test('only uses 30 fps during a hop', () => {
    const states = ['working', 'waiting', 'finished', 'idle'];
    for (const state of states) {
      for (let i = 0; i < 80; i++) {
        const pose = at(state, i * 0.05, i * 0.05);
        if (pose.fps === 30) assert.ok(pose.lift > 0, `${state} at ${i}`);
        assert.ok(pose.fps <= 30);
      }
    }
  });

  test('the rest pose stands still with eyes open, used for paused or reduced motion', () => {
    assert.deepEqual(motion.PEBBLE_REST, { lift: 0, sway: 0, tilt: 0, squash: 1, width: 1, eyeOpen: 1, fps: 12 });
  });
});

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

  test('moves the head only a little of the way toward the look, keeping the gesture roll', () => {
    const head = motion.headOffset({ pitch: 0.02, roll: 0.05 }, { yaw: LIMIT, pitch: -LIMIT, targetYaw: 0, targetPitch: 0 });
    assert.ok(Math.abs(head.yaw - LIMIT * 0.35) < 1e-9);
    assert.ok(Math.abs(head.pitch - (0.02 - LIMIT * 0.35)) < 1e-9);
    assert.equal(head.roll, 0.05);
  });

  test('registers its pointer listener as passive', () => {
    assert.deepEqual(motion.LOOK_LISTENER_OPTIONS, { passive: true });
  });
});

describe('pebble liveliness', () => {
  test('stretches tall in the air and squashes flat on landing during a hop', () => {
    const rising = motion.computePebblePose('waiting', 0.25, 0.25);
    assert.ok(rising.squash > 1 && rising.width < 1);
    assert.equal(motion.computePebblePose('waiting', 1.0, 1.0).squash, 1);
  });

  test('tilts only now and then while idle and stays flat most of the time', () => {
    const tilts = Array.from({ length: 220 }, (_, i) => motion.computePebblePose('idle', i * 0.1, 0).tilt);
    const tilted = tilts.filter((v) => Math.abs(v) > 0.01).length;
    assert.ok(tilted > 0 && tilted < tilts.length * 0.4);
    assert.ok(tilts.every((v) => Math.abs(v) <= 0.07 + 1e-9));
  });
});
