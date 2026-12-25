(function (root) {
  'use strict';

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
    if (!(rect.width > 0 && rect.height > 0)) return { yaw: 0, pitch: 0 };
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

  function headOffset(look) {
    return { pitch: -look.pitch * HEAD_FOLLOW, yaw: look.yaw * HEAD_FOLLOW };
  }

  const api = {
    LOOK_MAX_RAD,
    LOOK_LISTENER_OPTIONS,
    initialLook,
    pointerTarget,
    stepLook,
    lookMoving,
    headOffset,
  };
  root.QWCompanionMotion = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
