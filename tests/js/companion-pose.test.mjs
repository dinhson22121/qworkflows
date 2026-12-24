import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const pose = require('../../internal/platform/web/assets/static/companion-pose.js');
const STATIC = '../../internal/platform/web/assets/static/';
const read = (name) => readFileSync(new URL(STATIC + name, import.meta.url), 'utf8');
const FINGERS = ['Index', 'Middle', 'Ring', 'Little'];
const NO_HEAD = { pitch: 0, yaw: 0, roll: 0 };
const body = (timeSec, waveElapsedSec = null) => pose.composeBody({ timeSec, waveElapsedSec, head: NO_HEAD });

describe('companion hands', () => {
  test('curls every finger toward the palm, more toward the little finger', () => {
    for (const [side, direction] of [['left', -1], ['right', 1]]) {
      const curls = FINGERS.map((finger) => pose.REST[`${side}${finger}Proximal`][2] * direction);
      assert.ok(curls[0] > 0 && curls[3] < 0.6);
      assert.deepEqual(curls, [...curls].sort((a, b) => a - b));
      assert.equal(new Set(curls).size, 4);
    }
  });

  test('turns both thumbs in next to the hand, mirrored', () => {
    assert.ok(pose.REST.leftThumbMetacarpal[1] > 0);
    assert.equal(pose.REST.rightThumbMetacarpal[1], -pose.REST.leftThumbMetacarpal[1]);
  });

  test('keeps the wrists in line with the forearms at rest', () => {
    assert.deepEqual(pose.REST.leftHand, [0, 0, 0]);
    assert.deepEqual(pose.REST.rightHand, [0, 0, 0]);
  });
});

describe('companion pose blending', () => {
  test('moves only the bones the target names, by the given weight', () => {
    const out = pose.blendPose({ a: [0, 0, 0], b: [1, 1, 1] }, { a: [2, 4, 6] }, 0.5);
    assert.deepEqual(out, { a: [1, 2, 3], b: [1, 1, 1] });
  });

  test('every pose only names bones that the rest pose also drives, so nothing stays stuck', () => {
    for (const target of [pose.FOLDED, pose.WAVE]) {
      for (const bone of Object.keys(target)) assert.ok(bone in pose.REST, bone);
    }
  });

  test('folds the hands for a few seconds every 30 seconds and goes back', () => {
    assert.equal(pose.computeRestWeight(15), 0);
    assert.equal(pose.computeRestWeight(26), 1);
    assert.equal(pose.computeRestWeight(30), 0);
    const ramp = pose.computeRestWeight(21.75);
    assert.ok(ramp > 0 && ramp < 1);
    assert.deepEqual(body(26).bones.leftLowerArm, pose.FOLDED.leftLowerArm);
  });

  test('raises the right hand while waving and leaves the left arm at rest', () => {
    const mid = body(1, 0.7);
    assert.equal(mid.waving, true);
    assert.deepEqual(mid.bones.rightUpperArm, pose.WAVE.rightUpperArm);
    assert.deepEqual(mid.bones.leftUpperArm, body(1).bones.leftUpperArm);
    assert.equal(body(1, 2).waving, false);
  });

  test('breathes, sways a little and adds the head movement on top', () => {
    assert.notEqual(body(0).offset.y, body(0.8).offset.y);
    assert.notEqual(body(0).bones.leftUpperArm[2], body(1).bones.leftUpperArm[2]);
    const turned = pose.composeBody({ timeSec: 0, waveElapsedSec: null, head: { pitch: 0, yaw: 0.2, roll: 0 } });
    assert.ok(Math.abs(turned.bones.head[1] - body(0).bones.head[1] - 0.2) < 1e-9);
  });
});

describe('companion face', () => {
  test('smiles gently with the mouth closed', () => {
    const face = pose.composeFace({ timeSec: 1, talking: false, still: false });
    assert.ok(face.relaxed >= 0.5 && face.relaxed <= 0.8);
    assert.equal(face.aa, 0);
    assert.equal('happy' in face, false);
  });

  test('keeps the eyes open in a still picture, even at blink time', () => {
    assert.ok(pose.composeFace({ timeSec: 4.12, talking: false, still: false }).blink > 0.9);
    assert.equal(pose.composeFace({ timeSec: 4.12, talking: false, still: true }).blink, 0);
  });

  test('keeps the mouth closed in a still picture while the bubble text changes', () => {
    assert.equal(pose.composeFace({ timeSec: 0, talking: true, still: true }).aa, 0);
    assert.ok(pose.composeFace({ timeSec: 0, talking: true, still: false }).aa > 0);
  });

  test('blinks only inside the blink window and moves the mouth only while talking', () => {
    assert.equal(pose.computeBlinkWeight(3.7, 4, 0.2), 0);
    assert.ok(pose.computeBlinkWeight(3.9, 4, 0.2) > 0.99);
    assert.equal(pose.computeTalkingWeight(1, false), 0);
    assert.ok(pose.computeTalkingWeight(0.1, true) <= 0.55);
  });
});

describe('companion bubble text', () => {
  const css = read('companion3d.css');
  const rule = (selector) => css.split('\n}').find((block) => block.trim().startsWith(selector)) ?? '';

  test('wraps onto two balanced lines instead of cutting after one', () => {
    const text = rule('.qw-companion-bubble p {');
    assert.match(text, /-webkit-line-clamp: 2;/);
    assert.match(text, /text-wrap: balance;/);
    assert.doesNotMatch(text, /nowrap/);
  });

  test('leaves no pebble behind', () => {
    for (const name of ['companion3d.css', 'companion3d.js', 'companion-motion.js', 'companion.js', 'chat.css']) {
      assert.doesNotMatch(read(name), /pebble|c3d-shadow/i, name);
    }
  });
});
