(function (root) {
  'use strict';

  const pose = root.QWCompanionPose ?? require('./companion-pose.js');
  const { REST, FOLDED, ARMS, OPEN_CURL, arm, handCurl } = pose;

  const BASE = Object.freeze({ ...REST, spine: [0, 0, 0], chest: [0, 0, 0], head: [0, 0, 0.04] });
  const PRIORITY = Object.freeze({ idle: 1, work: 2, finished: 3, failed: 4, waiting: 5 });
  const SMALL_FPS = 20;
  const LARGE_FPS = 30;
  const STILL_FPS = 12;

  const curl = (side, c) => handCurl(side, [c, c + 0.1, c + 0.2, c + 0.3]);
  const both = (name, fingers) => ({ ...arm('left', ARMS[name]), ...arm('right', ARMS[name]), ...curl('left', fingers), ...curl('right', fingers) });
  const openHands = { ...handCurl('left', OPEN_CURL), ...handCurl('right', OPEN_CURL) };
  const chinHand = { ...arm('right', ARMS.chin), ...handCurl('right', [0.2, 0.9, 1.1, 1.2]) };
  const mouthHand = { ...arm('right', ARMS.mouth), ...curl('right', 0.3) };
  const supportArm = { ...arm('left', ARMS.support), ...curl('left', 0.2) };
  const raisedHand = { ...arm('right', ARMS.raised), ...handCurl('right', OPEN_CURL) };
  const head = (pitch, yaw = 0, roll = 0.04) => ({ head: [pitch, yaw, roll] });
  const lean = (spine, chest) => ({ spine: [spine, 0, 0], chest: [chest, 0, 0] });

  const aside = (pitch, roll) => ({ ...head(pitch, 0.06, roll), spine: [0, 0.08, 0], chest: [0, 0.11, 0] });

  function clip(spec) {
    return Object.freeze({ priority: PRIORITY.idle, blend: 0.4, fps: SMALL_FPS, loop: false, ...spec });
  }

  const TAP_CURLS = Object.freeze([[0.55, 0.12, 0.45, 0.2], [0.12, 0.5, 0.15, 0.5]]);

  function typingKey(at, leftUp, rightUp) {
    const hand = (side, up) => ({ ...arm(side, up ? ARMS.typingUp : ARMS.typing), ...handCurl(side, TAP_CURLS[up]) });
    return { at, bones: { ...hand('left', leftUp), ...hand('right', rightUp), ...aside(0.1, 0.05) }, gaze: [0.28, -0.14] };
  }

  function typingClip() {
    const taps = [[1, 0], [0, 1], [1, 0], [0, 1], [1, 0], [0, 1], [1, 0], [0, 1], [1, 0], [0, 1], [0, 0]];
    const keys = taps.map(([left, right], i) => typingKey(i * 0.22, left, right));
    keys.push(typingKey(3.4, 0, 0));
    return clip({ loop: true, duration: 3.6, priority: PRIORITY.work, blend: 0.45, keys });
  }

  const wavingArm = (side) => (side ? { ...arm('right', ARMS[side]), ...handCurl('right', OPEN_CURL) } : raisedHand);

  function waveClip(extra) {
    const raising = { at: 0, bones: { ...arm('right', ARMS.clapOpen), ...handCurl('right', OPEN_CURL), ...head(-0.02, 0, 0.06) } };
    const swings = [null, 'raisedOut', 'raisedIn', 'raisedOut', 'raisedIn', null];
    const waving = swings.map((side, i) => ({ at: 0.62 + i * 0.28, bones: { ...wavingArm(side), ...head(-0.02, 0, 0.08) }, face: { relaxed: 0.3, happy: 0.45 } }));
    const keys = [raising, { ...raising, at: 0.3 }, ...waving];
    return clip({ duration: 2.3, fps: LARGE_FPS, keys, ...extra });
  }

  const folded = { ...FOLDED };
  const restKeys = [
    { at: 0, bones: {} },
    { at: 21, bones: {} },
    { at: 22.5, bones: folded },
    { at: 28.5, bones: folded },
  ];

  const bowed = { ...folded, ...lean(0.2, 0.17), ...head(0.2) };
  const cheerKey = (at, hands, bounce) => ({
    at,
    bones: { ...both(hands, 0), ...openHands, ...head(-0.05, 0, 0.1) },
    face: { relaxed: 0, happy: 0.85 },
    root: [0, bounce],
  });
  const stretchKey = (at, sway) => ({
    at,
    bones: { ...both('stretch', 0.7), head: [-0.12, 0, sway], spine: [-0.04, 0, sway * 0.6], chest: [-0.08, 0, sway] },
    face: { relaxed: 0.6, blink: 1 },
    root: [0, 0.008],
  });
  const worriedFace = { relaxed: 0, sad: 0.75 };
  const sleeping = (pitch, chest) => ({
    bones: { ...head(pitch, 0.04, 0.16), ...lean(0.05, chest) },
    face: { relaxed: 0.45, blink: 1 },
    gaze: [0, 0],
  });

  const CLIPS = Object.freeze({
    rest: clip({ loop: true, duration: 30, fps: STILL_FPS, blend: 0.45, keys: restKeys }),
    restHigh: clip({ loop: true, duration: 30, fps: STILL_FPS, keys: [{ at: 0, bones: {} }] }),
    typing: typingClip(),
    screen: clip({
      loop: true,
      duration: 7,
      fps: STILL_FPS,
      priority: PRIORITY.work,
      keys: [
        { at: 0, bones: { ...aside(0.04, 0.07) }, gaze: [0.32, -0.04] },
        { at: 3, bones: { ...aside(0.09, 0.08) }, gaze: [0.28, -0.14] },
        { at: 4.5, bones: { ...aside(0.02, 0.05) }, gaze: [0.36, 0] },
      ],
    }),
    think: clip({
      loop: true,
      duration: 8,
      fps: STILL_FPS,
      priority: PRIORITY.work,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...supportArm, ...chinHand, ...head(-0.08, -0.06, -0.1) }, gaze: [-0.2, 0.25] },
        { at: 3.5, bones: { ...supportArm, ...chinHand, ...head(-0.11, 0.03, -0.12) }, gaze: [0.05, 0.3] },
        { at: 6, bones: { ...supportArm, ...chinHand, ...head(-0.06, -0.1, -0.06) }, gaze: [-0.24, 0.2] },
      ],
    }),
    thinkHigh: clip({
      loop: true,
      duration: 8,
      fps: STILL_FPS,
      priority: PRIORITY.work,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...chinHand, ...head(-0.08, -0.06, -0.1) }, gaze: [-0.2, 0.25] },
        { at: 4, bones: { ...chinHand, ...head(-0.1, 0.04, -0.12) }, gaze: [0.05, 0.3] },
      ],
    }),
    attention: clip({
      loop: true,
      duration: 2.6,
      fps: STILL_FPS,
      priority: PRIORITY.waiting,
      blend: 0.45,
      keys: [
        { at: 0, bones: { ...raisedHand, ...lean(0.09, 0.06), ...head(-0.09, 0, 0.09) }, face: { relaxed: 0.35 } },
        { at: 1.3, bones: { ...raisedHand, rightHand: [0.16, 0.09, 0.02], ...lean(0.11, 0.07), ...head(-0.11, 0, 0.11) }, face: { relaxed: 0.35 } },
      ],
    }),
    wave: waveClip({ priority: PRIORITY.waiting, blend: 0.45 }),
    byeWave: waveClip({ priority: PRIORITY.finished }),
    bow: clip({
      duration: 1.9,
      fps: LARGE_FPS,
      priority: PRIORITY.finished,
      blend: 0.4,
      keys: [
        { at: 0, bones: folded },
        { at: 0.7, bones: bowed, face: { relaxed: 0.8, blink: 1 } },
        { at: 1.2, bones: bowed, face: { relaxed: 0.8, blink: 1 } },
        { at: 1.8, bones: folded },
      ],
    }),
    nod: clip({
      duration: 1.1,
      priority: PRIORITY.work,
      blend: 0.3,
      keys: [
        { at: 0, bones: head(0) },
        { at: 0.3, bones: { ...head(0.38), ...lean(0.03, 0.05) } },
        { at: 0.55, bones: head(-0.04) },
        { at: 0.8, bones: { ...head(0.24), ...lean(0.02, 0.03) } },
        { at: 1.1, bones: head(0) },
      ],
    }),
    cheer: clip({
      duration: 2.5,
      fps: LARGE_FPS,
      priority: PRIORITY.finished,
      blend: 0.45,
      keys: [
        cheerKey(0, 'clapOpen', 0), cheerKey(0.55, 'clapOpen', 0), cheerKey(0.72, 'clap', 0.012),
        cheerKey(0.95, 'clapOpen', 0), cheerKey(1.18, 'clap', 0.012), cheerKey(1.41, 'clapOpen', 0),
        cheerKey(1.64, 'clap', 0.012), cheerKey(1.9, 'clapOpen', 0), cheerKey(2.15, 'clap', 0.012),
      ],
    }),
    worriedClasp: clip({
      duration: 4.5,
      priority: PRIORITY.failed,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...both('clasp', 0.7), ...head(0.1, 0, 0.17), ...lean(0.03, 0.02) }, face: worriedFace },
        { at: 2.2, bones: { ...both('clasp', 0.75), ...head(0.14, -0.08, 0.14), ...lean(0.04, 0.03) }, face: worriedFace },
        { at: 4.5, bones: { ...both('clasp', 0.7), ...head(0.1, 0.05, 0.17), ...lean(0.03, 0.02) }, face: worriedFace },
      ],
    }),
    worriedMouth: clip({
      duration: 4.5,
      priority: PRIORITY.failed,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...mouthHand, ...head(0.08, 0, -0.14) }, face: worriedFace },
        { at: 2.2, bones: { ...mouthHand, ...head(0.12, 0.07, -0.16) }, face: worriedFace },
        { at: 4.5, bones: { ...mouthHand, ...head(0.08, -0.04, -0.14) }, face: worriedFace },
      ],
    }),
    lookAround: clip({
      duration: 4.5,
      blend: 0.4,
      keys: [
        { at: 0, bones: head(0) },
        { at: 0.9, bones: { ...head(0, -0.1, 0), spine: [0, -0.11, 0], chest: [0, -0.15, 0] }, gaze: [-0.34, 0] },
        { at: 1.8, bones: { ...head(-0.03, -0.09, 0), spine: [0, -0.11, 0], chest: [0, -0.15, 0] }, gaze: [-0.32, 0.05] },
        { at: 2.9, bones: { ...head(0, 0.1, 0.06), spine: [0, 0.11, 0], chest: [0, 0.15, 0] }, gaze: [0.34, 0] },
        { at: 3.7, bones: { ...head(0.03, 0.09, 0.06), spine: [0, 0.11, 0], chest: [0, 0.15, 0] }, gaze: [0.32, -0.05] },
        { at: 4.5, bones: head(0) },
      ],
    }),
    stretch: clip({
      duration: 4.4,
      fps: LARGE_FPS,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...both('stretchRise', 0.5), ...head(0) }, face: { relaxed: 0.5 } },
        { at: 0.6, bones: { ...both('stretchRise', 0.7), ...head(-0.05) }, face: { relaxed: 0.6, blink: 0.6 } },
        stretchKey(1.5, 0.07),
        stretchKey(2.5, 0.09),
        stretchKey(3.4, -0.05),
        { at: 4.4, bones: { ...both('stretchRise', 0.5), ...head(0) }, face: { relaxed: 0.65 } },
      ],
    }),
    yawn: clip({
      duration: 3.4,
      priority: PRIORITY.work,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...mouthHand, ...head(0) }, face: { relaxed: 0.2, oh: 0.3 } },
        { at: 1, bones: { ...mouthHand, ...head(-0.14, 0, 0.08) }, face: { relaxed: 0, oh: 1, blink: 1 } },
        { at: 2.4, bones: { ...mouthHand, ...head(-0.16, 0, 0.08) }, face: { relaxed: 0, oh: 0.9, blink: 1 } },
        { at: 3.4, bones: { ...mouthHand, ...head(0.02) }, face: { relaxed: 0.4, blink: 0.5 } },
      ],
    }),
    dozeOff: clip({
      duration: 3.6,
      fps: STILL_FPS,
      blend: 0.5,
      keys: [
        { at: 0, bones: head(0.02), face: { blink: 0.5 } },
        { at: 1.4, ...sleeping(0.22, 0.02) },
        { at: 1.9, bones: head(0.02), face: { blink: 0.35 } },
        { at: 3.6, ...sleeping(0.36, 0.05) },
      ],
    }),
    doze: clip({
      loop: true,
      duration: 6,
      fps: STILL_FPS,
      blend: 0.5,
      breathRate: 0.55,
      keys: [{ at: 0, ...sleeping(0.36, 0.05) }, { at: 3, ...sleeping(0.4, 0.075) }],
    }),
    wake: clip({
      duration: 1.8,
      priority: PRIORITY.work,
      blend: 0.3,
      keys: [
        { at: 0, ...sleeping(0.3, 0.04) },
        { at: 0.35, bones: head(-0.08), face: { blink: 0, surprised: 0.45 } },
        { at: 0.6, bones: head(-0.04), face: { blink: 1 } },
        { at: 0.82, bones: head(-0.04), face: { blink: 0 } },
        { at: 1.02, bones: head(0), face: { blink: 1 } },
        { at: 1.25, bones: head(0.2), face: { blink: 0 } },
        { at: 1.8, bones: head(0) },
      ],
    }),
    giggle: clip({
      duration: 2.2,
      fps: LARGE_FPS,
      priority: PRIORITY.work,
      keys: [
        { at: 0, bones: { ...mouthHand, ...head(0.04, 0, -0.14) }, face: { relaxed: 0, happy: 0.9 } },
        { at: 0.45, bones: { ...mouthHand, ...head(0.1, 0, -0.17), ...lean(0.04, 0.03) }, face: { relaxed: 0, happy: 0.9 }, root: [0, -0.006] },
        { at: 0.75, bones: { ...mouthHand, ...head(0.04, 0, -0.14) }, face: { relaxed: 0, happy: 0.9 }, root: [0, 0.006] },
        { at: 1.05, bones: { ...mouthHand, ...head(0.1, 0, -0.17), ...lean(0.04, 0.03) }, face: { relaxed: 0, happy: 0.9 }, root: [0, -0.006] },
        { at: 2.2, bones: { ...mouthHand, ...head(0.04, 0, -0.14) }, face: { relaxed: 0, happy: 0.9 } },
      ],
    }),
    surprised: clip({
      duration: 1.8,
      fps: LARGE_FPS,
      priority: PRIORITY.work,
      blend: 0.25,
      keys: [
        { at: 0, bones: { ...both('clasp', 0.5), ...head(-0.08), ...lean(-0.04, -0.03) }, face: { relaxed: 0, surprised: 0.9 } },
        { at: 0.3, bones: { ...both('clasp', 0.5), ...head(-0.1), ...lean(-0.05, -0.04) }, face: { relaxed: 0, surprised: 0.9 }, root: [0, 0.022] },
        { at: 0.55, bones: { ...both('clasp', 0.5), ...head(-0.06) }, face: { relaxed: 0, surprised: 0.8 } },
        { at: 1.8, bones: { ...both('clasp', 0.5), ...head(0, 0, 0.1) }, face: { relaxed: 0.5, happy: 0.3 } },
      ],
    }),
    shy: clip({
      duration: 2.8,
      priority: PRIORITY.work,
      blend: 0.5,
      keys: [
        { at: 0, bones: { ...both('behind', 0.5), ...head(0.06, 0, 0.16) }, face: { relaxed: 1 } },
        { at: 0.9, bones: { ...both('behind', 0.5), ...head(0.14, -0.07, 0.19), chest: [0, 0.05, 0] }, face: { relaxed: 1, blink: 1 } },
        { at: 1.9, bones: { ...both('behind', 0.5), ...head(0.1, 0.07, 0.1), chest: [0, -0.05, 0] }, face: { relaxed: 0.8, happy: 0.35 } },
        { at: 2.8, bones: { ...both('behind', 0.5), ...head(0.04, 0, 0.1) }, face: { relaxed: 0.8 } },
      ],
    }),
  });

  const REACHES = Object.freeze({ mouth: mouthHand.rightUpperArm, chin: chinHand.rightUpperArm });

  const api = { BASE, PRIORITY, CLIPS, REACHES };
  root.QWCompanionClips = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
