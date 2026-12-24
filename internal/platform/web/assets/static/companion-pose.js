(function (root) {
  'use strict';

  const FINGERS = Object.freeze(['Index', 'Middle', 'Ring', 'Little']);
  const DISTAL_CURL = 0.6;
  const CURL_DIRECTION = Object.freeze({ left: -1, right: 1 });
  const RELAXED_CURL = Object.freeze([0.18, 0.28, 0.38, 0.48]);
  const FOLDED_CURL = Object.freeze([0.5, 0.6, 0.7, 0.8]);
  const OPEN_CURL = Object.freeze([0.04, 0.06, 0.1, 0.14]);
  const ARM_SWAY = 0.02;
  const SMILE_WEIGHT = 0.65;
  const BLINK_PERIOD_SEC = 4.2;
  const BLINK_DURATION_SEC = 0.16;
  const WAVE_DURATION_SEC = 1.4;
  const WAVE_EDGE = 0.2;
  const REST_PERIOD_SEC = 30;
  const REST_WINDOW = Object.freeze({ start: 21, end: 30, ramp: 1.5 });

  function handCurl(side, curls) {
    const bones = {};
    FINGERS.forEach((finger, i) => {
      const z = curls[i] * CURL_DIRECTION[side];
      bones[`${side}${finger}Proximal`] = [0, 0, z];
      bones[`${side}${finger}Intermediate`] = [0, 0, z];
      bones[`${side}${finger}Distal`] = [0, 0, z * DISTAL_CURL];
    });
    return bones;
  }

  const THUMBS = Object.freeze({ leftThumbMetacarpal: [0, 0.45, 0], rightThumbMetacarpal: [0, -0.45, 0] });

  const REST = Object.freeze({
    ...THUMBS,
    ...handCurl('left', RELAXED_CURL),
    ...handCurl('right', RELAXED_CURL),
    leftUpperArm: [0, 0, -1.38],
    rightUpperArm: [0, 0, 1.36],
    leftLowerArm: [0, -0.28, 0.03],
    rightLowerArm: [0, 0.28, -0.03],
    leftHand: [0, 0, 0],
    rightHand: [0, 0, 0],
  });

  const FOLDED = Object.freeze({
    ...THUMBS,
    ...handCurl('left', FOLDED_CURL),
    ...handCurl('right', FOLDED_CURL),
    leftUpperArm: [-0.19, -0.09, -1.32],
    rightUpperArm: [-0.07, 0.51, 1.3],
    leftLowerArm: [0.59, -0.93, -0.26],
    rightLowerArm: [0.19, 1, 0.16],
    leftHand: [0.02, -0.02, -0.43],
    rightHand: [0, -0.02, 0.46],
  });

  const WAVE = Object.freeze({
    ...handCurl('right', OPEN_CURL),
    rightThumbMetacarpal: [0, -0.1, 0],
    rightUpperArm: [0, -0.2, 0.72],
    rightLowerArm: [0, 1.45, -2.22],
    rightHand: [0, 0, 0],
  });

  function blendPose(base, target, weight) {
    const out = {};
    for (const [bone, from] of Object.entries(base)) {
      const to = target[bone] ?? from;
      out[bone] = from.map((value, i) => value + (to[i] - value) * weight);
    }
    return out;
  }

  function smoothStep(x) {
    const u = Math.min(Math.max(x, 0), 1);
    return u * u * (3 - 2 * u);
  }

  function computeRestWeight(timeSec) {
    if (!Number.isFinite(timeSec)) {
      return 0;
    }
    const phase = ((timeSec % REST_PERIOD_SEC) + REST_PERIOD_SEC) % REST_PERIOD_SEC;
    const { start, end, ramp } = REST_WINDOW;
    if (phase < start || phase >= end) {
      return 0;
    }
    return Math.min(smoothStep((phase - start) / ramp), smoothStep((end - phase) / ramp));
  }

  function computeIdlePose(timeSec) {
    const t = Number.isFinite(timeSec) ? timeSec : 0;
    return {
      breathY: Math.sin(t * 1.9) * 0.005,
      chestPitch: Math.sin(t * 1.9) * 0.022,
      spineSwayZ: Math.sin(t * 0.85) * 0.02,
      headYaw: Math.sin(t * 0.55) * 0.055,
      headPitch: Math.sin(t * 1.1) * 0.02,
      headRoll: 0.04,
      armSway: Math.sin(t * 0.9) * ARM_SWAY,
      weightX: Math.sin(t * 0.45) * 0.01,
    };
  }

  function computeWavePose(elapsedSec, durationSec = WAVE_DURATION_SEC) {
    if (!Number.isFinite(elapsedSec) || elapsedSec < 0 || elapsedSec >= durationSec || durationSec <= 0) {
      return { active: false, blend: 0, swing: 0 };
    }
    const progress = elapsedSec / durationSec;
    const blend = Math.min(1, progress / WAVE_EDGE, (1 - progress) / WAVE_EDGE);
    return { active: true, blend, swing: Math.sin(progress * Math.PI * 6) };
  }

  function wavePoseAt(swing) {
    const [x, y, z] = WAVE.rightLowerArm;
    return { ...WAVE, rightLowerArm: [x, y, z + swing * 0.16], rightHand: [0, 0, swing * 0.18] };
  }

  function composeBody({ timeSec, waveElapsedSec, head }) {
    const idle = computeIdlePose(timeSec);
    const wave = computeWavePose(waveElapsedSec);
    const rest = blendPose(REST, FOLDED, computeRestWeight(timeSec));
    rest.leftUpperArm[2] -= idle.armSway;
    rest.rightUpperArm[2] += idle.armSway;
    return {
      bones: {
        ...blendPose(rest, wavePoseAt(wave.swing), wave.blend),
        spine: [0, 0, idle.spineSwayZ],
        chest: [idle.chestPitch, 0, 0],
        head: [idle.headPitch + head.pitch, idle.headYaw + head.yaw, idle.headRoll + head.roll],
      },
      offset: { x: idle.weightX, y: idle.breathY },
      waving: wave.active,
    };
  }

  function computeBlinkWeight(timeSec, periodSec = BLINK_PERIOD_SEC, durationSec = BLINK_DURATION_SEC) {
    if (!Number.isFinite(timeSec) || periodSec <= 0 || durationSec <= 0) {
      return 0;
    }
    const phase = ((timeSec % periodSec) + periodSec) % periodSec;
    const windowStart = periodSec - durationSec;
    if (phase < windowStart) {
      return 0;
    }
    return Math.sin(((phase - windowStart) / durationSec) * Math.PI);
  }

  function computeTalkingWeight(timeSec, talking) {
    if (!talking || !Number.isFinite(timeSec)) {
      return 0;
    }
    return (0.5 + 0.5 * Math.sin(timeSec * 14)) * 0.55;
  }

  function composeFace({ timeSec, talking, still }) {
    return {
      relaxed: SMILE_WEIGHT,
      blink: still ? 0 : computeBlinkWeight(timeSec),
      aa: still ? 0 : computeTalkingWeight(timeSec, talking),
    };
  }

  const api = {
    REST,
    FOLDED,
    WAVE,
    WAVE_DURATION_SEC,
    blendPose,
    computeRestWeight,
    computeIdlePose,
    computeWavePose,
    computeBlinkWeight,
    computeTalkingWeight,
    composeBody,
    composeFace,
  };
  root.QWCompanionPose = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
