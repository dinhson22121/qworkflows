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

  const LOOK_MAX_RAD = (15 * Math.PI) / 180;
  const LOOK_HOLD_SEC = 3;
  const LOOK_EASE_PER_SEC = 4;
  const HEAD_FOLLOW = 0.35;
  const LOOK_LISTENER_OPTIONS = Object.freeze({ passive: true });

  function clampUnit(value) {
    return Math.min(1, Math.max(-1, value));
  }

  function initialLook() {
    return { yaw: 0, pitch: 0, targetYaw: 0, targetPitch: 0, lastMoveSec: -Infinity };
  }

  function pointerTarget(point, rect) {
    const nx = clampUnit((point.x - (rect.left + rect.width / 2)) / (rect.width / 2));
    const ny = clampUnit((point.y - (rect.top + rect.height / 2)) / (rect.height / 2));
    return { yaw: nx * LOOK_MAX_RAD, pitch: -ny * LOOK_MAX_RAD };
  }

  function stepLook(state, { nowSec, dtSec, point, rect, allowed }) {
    let next = state;
    if (!allowed) {
      next = { ...state, targetYaw: 0, targetPitch: 0 };
    } else if (point && rect) {
      const target = pointerTarget(point, rect);
      next = { ...state, targetYaw: target.yaw, targetPitch: target.pitch, lastMoveSec: nowSec };
    } else if (nowSec - state.lastMoveSec > LOOK_HOLD_SEC) {
      next = { ...state, targetYaw: 0, targetPitch: 0 };
    }
    const ease = Math.min(1, Math.max(dtSec, 0) * LOOK_EASE_PER_SEC);
    return {
      ...next,
      yaw: next.yaw + (next.targetYaw - next.yaw) * ease,
      pitch: next.pitch + (next.targetPitch - next.pitch) * ease,
    };
  }

  function lookMoving(state) {
    return Math.abs(state.yaw - state.targetYaw) > 1e-3 || Math.abs(state.pitch - state.targetPitch) > 1e-3;
  }

  function headOffset(gesturePose, look) {
    return {
      pitch: gesturePose.pitch + look.pitch * HEAD_FOLLOW,
      yaw: look.yaw * HEAD_FOLLOW,
      roll: gesturePose.roll,
    };
  }

  const api = {
    LOOK_MAX_RAD,
    LOOK_LISTENER_OPTIONS,
    initialLook,
    pointerTarget,
    stepLook,
    lookMoving,
    headOffset,
    gestureDelaySec,
    pickGesture,
    initialGesture,
    stepGesture,
    gesturePoseAt,
  };
  root.QWCompanionMotion = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
