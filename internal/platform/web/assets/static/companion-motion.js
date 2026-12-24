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

  const PEBBLE_REST = Object.freeze({ lift: 0, sway: 0, tilt: 0, squash: 1, eyeOpen: 1, fps: 12 });
  const PEBBLE_ASLEEP = Object.freeze({ ...PEBBLE_REST, eyeOpen: 0 });
  const PEBBLE_HOP_SEC = 0.5;
  const PEBBLE_HOP_HEIGHT = 0.55;
  const PEBBLE_WAIT_PERIOD_SEC = 2;
  const PEBBLE_FINISH_HOP_SEC = 0.7;
  const PEBBLE_FINISH_HOPS = 3;
  const PEBBLE_WOBBLE_SEC = 1.6;
  const PEBBLE_WOBBLE_TILT = 0.12;
  const PEBBLE_BREATH_SEC = 4.5;
  const PEBBLE_BREATH_AMOUNT = 0.035;
  const PEBBLE_BLINK_PERIOD_SEC = 3.8;
  const PEBBLE_BLINK_SEC = 0.14;

  function hopLift(phaseSec, durationSec, height) {
    if (phaseSec < 0 || phaseSec >= durationSec) {
      return 0;
    }
    return Math.sin((phaseSec / durationSec) * Math.PI) * height;
  }

  function blinkOpen(elapsedSec) {
    const phase = elapsedSec % PEBBLE_BLINK_PERIOD_SEC;
    const closeAt = PEBBLE_BLINK_PERIOD_SEC - PEBBLE_BLINK_SEC;
    if (phase < closeAt) {
      return 1;
    }
    return 1 - Math.sin(((phase - closeAt) / PEBBLE_BLINK_SEC) * Math.PI);
  }

  function hopPose(lift, eyeOpen) {
    return { lift, sway: 0, tilt: 0, squash: 1, eyeOpen, fps: lift > 0 ? 30 : 12 };
  }

  function workingPose(elapsedSec) {
    const phase = (elapsedSec / PEBBLE_WOBBLE_SEC) * Math.PI * 2;
    return {
      lift: 0,
      sway: Math.sin(phase) * 0.04,
      tilt: Math.sin(phase) * PEBBLE_WOBBLE_TILT,
      squash: 1,
      eyeOpen: blinkOpen(elapsedSec),
      fps: 20,
    };
  }

  function waitingPose(elapsedSec) {
    const phase = elapsedSec % PEBBLE_WAIT_PERIOD_SEC;
    return hopPose(hopLift(phase, PEBBLE_HOP_SEC, PEBBLE_HOP_HEIGHT), blinkOpen(elapsedSec));
  }

  function finishedPose(elapsedSec, sinceChangeSec) {
    const hopsSec = PEBBLE_FINISH_HOP_SEC * PEBBLE_FINISH_HOPS;
    if (sinceChangeSec >= hopsSec) {
      return { ...PEBBLE_REST, eyeOpen: blinkOpen(elapsedSec) };
    }
    const phase = sinceChangeSec % PEBBLE_FINISH_HOP_SEC;
    return hopPose(hopLift(phase, PEBBLE_FINISH_HOP_SEC * 0.7, PEBBLE_HOP_HEIGHT), 1);
  }

  function idlePose(elapsedSec) {
    const breath = Math.sin((elapsedSec / PEBBLE_BREATH_SEC) * Math.PI * 2);
    return { ...PEBBLE_ASLEEP, squash: 1 + breath * PEBBLE_BREATH_AMOUNT };
  }

  function computePebblePose(state, elapsedSec, sinceChangeSec) {
    const t = Number.isFinite(elapsedSec) ? elapsedSec : 0;
    const since = Number.isFinite(sinceChangeSec) ? Math.max(sinceChangeSec, 0) : 0;
    if (state === 'working') return workingPose(t);
    if (state === 'waiting') return waitingPose(t);
    if (state === 'finished') return finishedPose(t, since);
    return idlePose(t);
  }

  const api = {
    gestureDelaySec,
    pickGesture,
    initialGesture,
    stepGesture,
    gesturePoseAt,
    computePebblePose,
    PEBBLE_REST,
  };
  root.QWCompanionMotion = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
