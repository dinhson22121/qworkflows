(function (root) {
  'use strict';

  const IDLE_GAP_SEC = Object.freeze({ min: 8, max: 18 });
  const TALK_GAP_SEC = Object.freeze({ min: 5, max: 10 });
  const GESTURE_SEC = 0.9;
  const NOD_PITCH = 0.07;
  const TILT_ROLL = 0.08;
  const NO_POSE = Object.freeze({ pitch: 0, roll: 0 });

  function gestureDelaySec(random, talking) {
    const gap = talking ? TALK_GAP_SEC : IDLE_GAP_SEC;
    return gap.min + random() * (gap.max - gap.min);
  }

  function pickGesture(random) {
    return random() < 0.5 ? 'nod' : 'tilt';
  }

  function initialGesture() {
    return Object.freeze({ kind: null, startSec: 0, nextAtSec: null });
  }

  function stepGesture(state, { nowSec, random, talking, allowed }) {
    if (!allowed) {
      return state;
    }
    const running = state.kind !== null && nowSec - state.startSec < GESTURE_SEC;
    const base = running ? state : { ...state, kind: null };
    if (base.nextAtSec === null) {
      return { ...base, nextAtSec: nowSec + gestureDelaySec(random, talking) };
    }
    if (running || nowSec < base.nextAtSec) {
      return base;
    }
    return {
      kind: pickGesture(random),
      startSec: nowSec,
      nextAtSec: nowSec + gestureDelaySec(random, talking),
    };
  }

  function gesturePoseAt(state, nowSec) {
    if (state.kind === null) {
      return NO_POSE;
    }
    const progress = (nowSec - state.startSec) / GESTURE_SEC;
    if (progress < 0 || progress >= 1) {
      return NO_POSE;
    }
    const bump = Math.sin(progress * Math.PI);
    if (state.kind === 'nod') {
      return { pitch: bump * NOD_PITCH, roll: 0 };
    }
    return { pitch: 0, roll: bump * TILT_ROLL };
  }

  const api = { gestureDelaySec, pickGesture, initialGesture, stepGesture, gesturePoseAt };
  root.QWCompanionMotion = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
