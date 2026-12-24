(function (root) {
  'use strict';

  const FINGERS = Object.freeze(['Index', 'Middle', 'Ring', 'Little']);
  const DISTAL_CURL = 0.6;
  const CURL_DIRECTION = Object.freeze({ left: -1, right: 1 });
  const RELAXED_CURL = Object.freeze([0.18, 0.28, 0.38, 0.48]);
  const FOLDED_CURL = Object.freeze([0.5, 0.6, 0.7, 0.8]);
  const OPEN_CURL = Object.freeze([0.04, 0.06, 0.1, 0.14]);
  const BLINK_PERIOD_SEC = 4.2;
  const BLINK_DURATION_SEC = 0.16;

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

  const mirrorEuler = ([x, y, z]) => [x, -y, -z];

  function arm(side, [upper, lower, hand]) {
    const turn = side === 'left' ? (euler) => euler : mirrorEuler;
    return { [`${side}UpperArm`]: turn(upper), [`${side}LowerArm`]: turn(lower), [`${side}Hand`]: turn(hand) };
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

  const ARMS = Object.freeze({
    typing: [[-0.2, -0.32, -1.2], [0.62, -1.53, 0.43], [0.18, 0.45, -0.2]],
    chin: [[-0.78, -1.78, -1.96], [-0.35, -2.61, 0.64], [-0.15, -0.04, -0.41]],
    support: [[-0.26, -0.48, -1.43], [0.17, -1.49, -0.52], [-0.17, -0.13, -0.41]],
    raised: [[-0.36, 0.01, -0.84], [-1.05, -2.2, -0.18], [0.16, -0.09, 0.21]],
    raisedIn: [[-0.32, -0.05, -0.86], [-0.97, -2.38, -0.18], [0.17, -0.3, 0.14]],
    raisedOut: [[-0.3, -0.04, -0.87], [-1.23, -1.96, -0.19], [0.15, 0.03, 0.24]],
    typingUp: [[0.03, -0.76, -1.07], [-0.79, -1.59, -0.47], [0.18, 0.45, -0.15]],
    clap: [[0.03, -0.75, -1.05], [-0.14, -1.92, -0.05], [0.14, -0.45, 0.61]],
    clapOpen: [[0, -0.41, -1.05], [-0.02, -1.95, -0.03], [0.13, -0.45, 0.61]],
    clasp: [[-0.74, 0.93, -0.9], [1.32, -2.12, -0.33], [0.16, -0.48, 0.36]],
    mouth: [[-0.49, -1.05, -1.4], [0.09, -2.48, 0.54], [-0.17, 0.45, -0.46]],
    stretch: [[1.45, 1.24, 0.42], [1.46, 0, -1], [-0.18, 0.45, -0.39]],
    stretchRise: [[-0.53, -1.03, -0.61], [0.38, -1.32, 0.6], [0.19, -0.15, 0.33]],
    behind: [[0.51, -0.58, -1.1], [0.78, -1.12, -0.25], [0.15, 0.12, 0.28]],
  });

  function quatMultiply([ax, ay, az, aw], [bx, by, bz, bw]) {
    return [
      aw * bx + ax * bw + ay * bz - az * by,
      aw * by - ax * bz + ay * bw + az * bx,
      aw * bz + ax * by - ay * bx + az * bw,
      aw * bw - ax * bx - ay * by - az * bz,
    ];
  }

  function quatFromEuler([x, y, z]) {
    const half = (angle) => [Math.sin(angle / 2), Math.cos(angle / 2)];
    const [sx, cx] = half(x);
    const [sy, cy] = half(y);
    const [sz, cz] = half(z);
    return quatMultiply(quatMultiply([sx, 0, 0, cx], [0, sy, 0, cy]), [0, 0, sz, cz]);
  }

  function slerp(from, to, weight) {
    let dot = from[0] * to[0] + from[1] * to[1] + from[2] * to[2] + from[3] * to[3];
    const sign = dot < 0 ? -1 : 1;
    dot *= sign;
    let a = 1 - weight;
    let b = weight;
    if (dot < 0.9995) {
      const theta = Math.acos(dot);
      a = Math.sin(a * theta) / Math.sin(theta);
      b = Math.sin(b * theta) / Math.sin(theta);
    }
    const out = from.map((value, i) => value * a + to[i] * sign * b);
    const length = Math.hypot(...out);
    return out.map((value) => value / length);
  }

  function smoothStep(x) {
    const u = Math.min(Math.max(x, 0), 1);
    return u * u * (3 - 2 * u);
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

  function lifeAt(timeSec, rate = 1) {
    const t = (Number.isFinite(timeSec) ? timeSec : 0) * rate;
    return {
      bones: {
        spine: [0, 0, Math.sin(t * 0.85) * 0.018],
        chest: [Math.sin(t * 1.9) * 0.022, 0, 0],
        head: [Math.sin(t * 1.1) * 0.015, Math.sin(t * 0.55) * 0.045, 0],
      },
      root: [Math.sin(t * 0.45) * 0.008, Math.sin(t * 1.9) * 0.005],
    };
  }

  function faceAt(face, { timeSec, talking, still }) {
    if (still) {
      return { ...face, blink: 0, aa: 0, oh: 0 };
    }
    const speech = face.oh > 0 ? 0 : computeTalkingWeight(timeSec, talking);
    return { ...face, blink: Math.max(face.blink, computeBlinkWeight(timeSec)), aa: Math.max(face.aa, speech) };
  }

  const api = {
    REST,
    FOLDED,
    ARMS,
    OPEN_CURL,
    arm,
    handCurl,
    quatMultiply,
    quatFromEuler,
    slerp,
    smoothStep,
    computeBlinkWeight,
    computeTalkingWeight,
    lifeAt,
    faceAt,
  };
  root.QWCompanionPose = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
