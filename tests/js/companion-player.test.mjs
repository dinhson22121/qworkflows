import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const retarget = require('../../internal/platform/web/assets/static/companion-retarget.js');
const playerMod = require('../../internal/platform/web/assets/static/companion-player.js');

const deg = (d) => (d * Math.PI) / 180;
const rotZ = (rad) => [0, 0, Math.sin(rad / 2), Math.cos(rad / 2)];
const rotX = (rad) => [Math.sin(rad / 2), 0, 0, Math.cos(rad / 2)];

function assertQuatClose(actual, expected, eps = 1e-4) {
  const dot = Math.abs(actual[0] * expected[0] + actual[1] * expected[1] + actual[2] * expected[2] + actual[3] * expected[3]);
  assert.ok(dot > 1 - eps, `expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)} (dot=${dot})`);
}

function makeNode(name, { position = [0, 0, 0], quaternion = [0, 0, 0, 1], children = [] } = {}) {
  const node = { name, position: { x: position[0], y: position[1], z: position[2] }, quaternion: { x: quaternion[0], y: quaternion[1], z: quaternion[2], w: quaternion[3] }, children };
  children.forEach((c) => { c.parent = node; });
  return node;
}

function makeClip({ name = 'wave', armEnd = [0, 0, 0, 1], withFinger = false } = {}) {
  const leftHand = makeNode('hand_l', { position: [0.25, 0, 0] });
  const leftLower = makeNode('lowerarm_l', { position: [0.3, 0, 0], children: [leftHand] });
  const leftUpper = makeNode('upperarm_l', { position: [0.15, 0.4, 0], quaternion: rotZ(deg(-45)), children: [leftLower] });
  const chest = makeNode('spine_02', { position: [0, 0.2, 0], children: [leftUpper] });
  const spine = makeNode('spine_01', { position: [0, 0.15, 0], children: [chest] });
  const thighL = makeNode('thigh_l', { position: [0.1, -0.1, 0] });
  const pelvis = makeNode('pelvis', { position: [0, 1.0, 0], children: [spine, thighL] });
  const tracks = [
    { name: 'pelvis.position', times: new Float32Array([0, 1]), values: new Float32Array([0, 1.0, 0, 0.5, 1.2, 0.4]) },
    { name: 'pelvis.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
    { name: 'spine_01.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
    { name: 'upperarm_l.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([...rotZ(deg(-45)), ...armEnd]) },
    { name: 'thigh_l.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, ...rotX(deg(30))]) },
  ];
  if (withFinger) {
    tracks.push({ name: 'index_01_l.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([...rotZ(deg(-80)), ...rotZ(deg(-80))]) });
  }
  return retarget.compileClip({ scene: makeNode('Root', { children: [pelvis] }), animations: [{ name, duration: 1.0, tracks }] });
}

test('upperBodyOnly omits legs and hips and zeroes hipsOffset', () => {
  const clip = makeClip();
  const frame = playerMod.sampleClip(clip, 1, { loop: false, upperBodyOnly: true, targetRestHipsY: 0.8 });
  assert.equal(frame.bones.hips, undefined);
  assert.equal(frame.bones.leftUpperLeg, undefined);
  assert.ok(frame.bones.leftUpperArm);
  assert.deepEqual(frame.hipsOffset, [0, 0, 0]);
});

test('player blends softly over 0.3s, handles loop seam, once mode, and stop', () => {
  const clipA = makeClip({ armEnd: rotZ(deg(-45)) });
  const clipB = makeClip({ armEnd: rotZ(deg(45)) });
  const player = playerMod.createPlayer({ targetRestHipsY: 1.0 });

  assert.equal(player.step(0.1).active, false);
  player.play(clipA, { loop: true, blendSec: 0, soften: false });
  assertQuatClose(player.step(0.5).bones.leftUpperArm, rotZ(deg(-45)));

  player.play(clipB, { loop: false, blendSec: 0.3, soften: false });
  const mid = player.step(0.15);
  assert.ok(mid.bones.leftUpperArm[2] > -0.35 && mid.bones.leftUpperArm[2] < 0.35);
  assert.equal(mid.done, false);

  assert.equal(player.step(0.2).done, false);
  const finished = player.step(2.0);
  assert.equal(finished.done, true);
  assertQuatClose(finished.bones.leftUpperArm, rotZ(deg(45)));

  player.play(clipB, { loop: true, blendSec: 0, soften: false });
  const wrapped = player.step(1.25);
  assert.equal(wrapped.done, false);
  assert.ok(wrapped.timeSec >= 0 && wrapped.timeSec < 1.0);

  player.stop();
  assert.equal(player.step(0.1).active, false);
});

test('loop seam blends smoothly back to t=0 and soften relaxes Idle_Loop fingers', () => {
  const clip = makeClip({ name: 'Idle_Loop', armEnd: rotZ(deg(45)), withFinger: true });
  const nearEnd = playerMod.sampleClip(clip, 0.99, { loop: true });
  const atStart = playerMod.sampleClip(clip, 0, { loop: true });
  assertQuatClose(nearEnd.bones.leftUpperArm, atStart.bones.leftUpperArm, 0.05);

  const rawIdle = playerMod.sampleClip(clip, 0, { loop: false, soften: false });
  const softIdle = playerMod.sampleClip(clip, 0, { loop: false, soften: true });
  assert.ok(Math.abs(softIdle.bones.leftIndexProximal[2]) < Math.abs(rawIdle.bones.leftIndexProximal[2]));
});

test('applyToVrm and warmUpVrm update bones and spring bones without touching expressions', () => {
  const applied = {};
  let hipsPosSet = null;
  let updates = 0;
  let exprCalls = 0;
  const vrm = {
    humanoid: {
      getNormalizedBoneNode(name) {
        return {
          quaternion: { set(x, y, z, w) { applied[name] = [x, y, z, w]; } },
          position: { set(x, y, z) { if (name === 'hips') hipsPosSet = [x, y, z]; } },
        };
      },
    },
    expressionManager: { setValue() { exprCalls++; } },
    update() { updates++; },
  };
  const clip = makeClip();
  const frame = playerMod.sampleClip(clip, 1.0, { loop: false, inPlace: false, targetRestHipsY: 0.8 });
  playerMod.warmUpVrm(vrm, frame, { durationSec: 1.0, stepSec: 1 / 60, baseHipsPos: [0, 0.8, 0] });
  assert.ok(applied.leftUpperArm);
  assert.ok(hipsPosSet && Math.abs(hipsPosSet[0] - 0.4) < 1e-4 && Math.abs(hipsPosSet[1] - 0.96) < 1e-4);
  assert.equal(updates, 60);
  assert.equal(exprCalls, 0);
});
