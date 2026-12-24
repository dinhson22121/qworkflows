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

describe('companion arms', () => {
  test('mirrors one arm pose onto the other side', () => {
    const bones = pose.arm('right', pose.ARMS.raised);
    const left = pose.arm('left', pose.ARMS.raised);
    assert.deepEqual(bones.rightUpperArm, [left.leftUpperArm[0], -left.leftUpperArm[1], -left.leftUpperArm[2]]);
  });
});

describe('companion blink and talk', () => {
  test('blinks only inside the blink window and moves the mouth only while talking', () => {
    assert.equal(pose.computeBlinkWeight(3.7, 4, 0.2), 0);
    assert.ok(pose.computeBlinkWeight(3.9, 4, 0.2) > 0.99);
    assert.equal(pose.computeTalkingWeight(1, false), 0);
    assert.ok(pose.computeTalkingWeight(0.1, true) <= 0.55);
  });
});

describe('companion life layer and face', () => {
  test('breathes and sways a little, slower when asked and not at all in a still picture', () => {
    const at = (t, rate = 1) => pose.lifeAt(t, rate);
    assert.notEqual(at(0.8).root[1], at(0).root[1]);
    assert.ok(Math.abs(at(1, 0.5).root[1] - at(0.5).root[1]) < 1e-9);
    assert.deepEqual(at(3, 0).root, [0, 0]);
  });

  const smile = { relaxed: 0.65, happy: 0, sad: 0, surprised: 0, oh: 0, aa: 0, blink: 0 };

  test('adds blinking and talking over the face of the motion', () => {
    assert.ok(pose.faceAt(smile, { timeSec: 4.12, talking: false, still: false }).blink > 0.9);
    assert.ok(pose.faceAt(smile, { timeSec: 0, talking: true, still: false }).aa > 0);
    assert.equal(pose.faceAt({ ...smile, oh: 1 }, { timeSec: 0, talking: true, still: false }).aa, 0);
  });

  test('keeps the eyes open and the mouth closed in a still picture', () => {
    const face = pose.faceAt(smile, { timeSec: 4.12, talking: true, still: true });
    assert.equal(face.blink, 0);
    assert.equal(face.aa, 0);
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
