import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const retarget = require('../../internal/platform/web/assets/static/companion-retarget.js');
const player = require('../../internal/platform/web/assets/static/companion-player.js');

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

function makeAPoseGltf({ armKeyQuat = [0, 0, 0, 1], lowerKeyQuat = [0, 0, 0, 1] } = {}) {
  const leftHand = makeNode('hand_l', { position: [0.25, 0, 0] });
  const leftLower = makeNode('lowerarm_l', { position: [0.3, 0, 0], children: [leftHand] });
  const leftUpper = makeNode('upperarm_l', { position: [0.15, 0.4, 0], quaternion: rotZ(deg(-45)), children: [leftLower] });
  const rightHand = makeNode('hand_r', { position: [-0.25, 0, 0] });
  const rightLower = makeNode('lowerarm_r', { position: [-0.3, 0, 0], children: [rightHand] });
  const rightUpper = makeNode('upperarm_r', { position: [-0.15, 0.4, 0], quaternion: rotZ(deg(45)), children: [rightLower] });
  const head = makeNode('head', { position: [0, 0.2, 0] });
  const neck = makeNode('neck_01', { position: [0, 0.15, 0], children: [head] });
  const chest = makeNode('spine_02', { position: [0, 0.2, 0], children: [neck, leftUpper, rightUpper] });
  const spine = makeNode('spine_01', { position: [0, 0.15, 0], children: [chest] });
  const thighL = makeNode('thigh_l', { position: [0.1, -0.1, 0] });
  const extra = makeNode('weapon_socket');
  const pelvis = makeNode('pelvis', { position: [0, 1.0, 0], children: [spine, thighL, extra] });
  return {
    scene: makeNode('Root', { children: [pelvis] }),
    animations: [{
      name: 'wave',
      duration: 1.0,
      tracks: [
        { name: 'pelvis.position', times: new Float32Array([0, 1]), values: new Float32Array([0, 1.0, 0, 0.5, 1.2, 0.4]) },
        { name: 'pelvis.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
        { name: 'spine_01.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
        { name: 'upperarm_l.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([...rotZ(deg(-45)), ...armKeyQuat]) },
        { name: 'lowerarm_l.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, ...lowerKeyQuat]) },
        { name: 'thigh_l.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, ...rotX(deg(30))]) },
        { name: 'weapon_socket.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
      ],
    }],
  };
}

test('mapBoneName maps VRM, Unreal/Quaternius, Blender Rigify and finger names', () => {
  assert.equal(retarget.mapBoneName('pelvis'), 'hips');
  assert.equal(retarget.mapBoneName('spine_01'), 'spine');
  assert.equal(retarget.mapBoneName('upperarm_l'), 'leftUpperArm');
  assert.equal(retarget.mapBoneName('thumb_01_l'), 'leftThumbMetacarpal');
  assert.equal(retarget.mapBoneName('pinky_03_r'), 'rightLittleDistal');
  assert.equal(retarget.mapBoneName('DEF-hips'), 'hips');
  assert.equal(retarget.mapBoneName('DEF-spine.001'), 'spine');
  assert.equal(retarget.mapBoneName('DEF-spine002'), 'chest');
  assert.equal(retarget.mapBoneName('DEF-upper_arm.L'), 'leftUpperArm');
  assert.equal(retarget.mapBoneName('DEF-upper_armL'), 'leftUpperArm');
  assert.equal(retarget.mapBoneName('DEF-forearm.R'), 'rightLowerArm');
  assert.equal(retarget.mapBoneName('DEF-f_index.01.L'), 'leftIndexProximal');
  assert.equal(retarget.mapBoneName('DEF-thumb03R'), 'rightThumbDistal');
  assert.equal(retarget.mapBoneName('mixamorig:LeftHand'), 'leftHand');
  assert.equal(retarget.mapBoneName('weapon_socket'), null);
  assert.equal(retarget.mapBoneName(''), null);
});

test('A-pose skeleton retargets arm pose accurately onto T-pose character', () => {
  const clip = retarget.compileClip(makeAPoseGltf({ armKeyQuat: [0, 0, 0, 1], lowerKeyQuat: rotZ(deg(90)) }));
  assert.deepEqual(clip.unknownBones, ['weapon_socket']);

  const atStart = player.sampleClip(clip, 0, { loop: false, inPlace: true, targetRestHipsY: 0.8 });
  assertQuatClose(atStart.bones.leftUpperArm, rotZ(deg(-45)));
  assertQuatClose(atStart.bones.leftLowerArm, [0, 0, 0, 1]);

  const atEnd = player.sampleClip(clip, 1.0, { loop: false, inPlace: true, targetRestHipsY: 0.8 });
  assertQuatClose(atEnd.bones.leftUpperArm, [0, 0, 0, 1]);
  assertQuatClose(atEnd.bones.leftLowerArm, rotZ(deg(90)));
  assert.equal(atEnd.hipsOffset[0], 0);
  assert.equal(atEnd.hipsOffset[2], 0);
  assert.ok(Math.abs(atEnd.hipsOffset[1] - 0.16) < 1e-4);
});

test('VRMC_vrm_animation extension maps nodes by index', () => {
  const n0 = makeNode('B_Hips', { position: [0, 0.9, 0] });
  const n1 = makeNode('B_Spine', { position: [0, 0.2, 0] });
  const n2 = makeNode('B_LArm', { position: [0.2, 0.3, 0] });
  n0.children.push(n1); n1.parent = n0;
  n1.children.push(n2); n2.parent = n1;
  const gltf = {
    scene: makeNode('Scene', { children: [n0] }),
    parser: {
      json: {
        nodes: [{ name: 'B_Hips' }, { name: 'B_Spine' }, { name: 'B_LArm' }],
        extensions: { VRMC_vrm_animation: { humanoid: { humanBones: { hips: { node: 0 }, spine: { node: 1 }, leftUpperArm: { node: 2 } } } } },
      },
    },
    animations: [{
      name: 'vrma_wave',
      duration: 1,
      tracks: [
        { name: 'B_Hips.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
        { name: 'B_Spine.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1]) },
        { name: 'B_LArm.quaternion', times: new Float32Array([0, 1]), values: new Float32Array([0, 0, 0, 1, ...rotZ(deg(60))]) },
      ],
    }],
  };
  const clip = retarget.compileClip(gltf, { animationName: 'vrma_wave' });
  assert.equal(clip.format, 'vrma');
  assertQuatClose(player.sampleClip(clip, 1, { loop: false }).bones.leftUpperArm, rotZ(deg(60)));
});

test('compileClip refuses bad files and handles quaternion edge cases', () => {
  assert.throws(() => retarget.compileClip(makeAPoseGltf(), { byteLength: retarget.LIMITS.maxBytes + 1 }), /file_too_large/);
  assert.throws(() => retarget.compileClip({ scene: makeNode('Root'), animations: [] }), /no_animation/);

  const manyTracks = makeAPoseGltf();
  for (let i = 0; i < retarget.LIMITS.maxTracks + 2; i++) {
    manyTracks.animations[0].tracks.push({ name: `u${i}.quaternion`, times: new Float32Array([0]), values: new Float32Array([0, 0, 0, 1]) });
  }
  assert.throws(() => retarget.compileClip(manyTracks), /too_many_tracks/);

  const tooManyKeys = makeAPoseGltf();
  const bigN = retarget.LIMITS.maxKeysPerTrack + 1;
  tooManyKeys.animations[0].tracks[3].times = new Float32Array(bigN);
  tooManyKeys.animations[0].tracks[3].values = new Float32Array(bigN * 4);
  assert.throws(() => retarget.compileClip(tooManyKeys), /too_many_keys/);

  const nanGltf = makeAPoseGltf();
  nanGltf.animations[0].tracks[3].values[0] = Number.NaN;
  assert.throws(() => retarget.compileClip(nanGltf), /invalid_number/);

  const negTime = makeAPoseGltf();
  negTime.animations[0].tracks[3].times = new Float32Array([-0.1, 1]);
  assert.throws(() => retarget.compileClip(negTime), /invalid_number/);

  const unsortedGltf = makeAPoseGltf();
  unsortedGltf.animations[0].tracks[3].times = new Float32Array([1, 0]);
  assert.throws(() => retarget.compileClip(unsortedGltf), /unsorted_times/);

  const zeroQuat = makeAPoseGltf();
  zeroQuat.animations[0].tracks[3].values = new Float32Array([0, 0, 0, 0, 0, 0, 0, 1]);
  assert.throws(() => retarget.compileClip(zeroQuat), /zero_quaternion/);

  const unnormQuat = makeAPoseGltf();
  unnormQuat.animations[0].tracks[3].values = new Float32Array([2, 0, 0, 0, 0, 0, 0, 1]);
  assert.throws(() => retarget.compileClip(unnormQuat), /unnormalised_quaternion/);

  const noMain = {
    scene: makeNode('Root', { children: [makeNode('prop_box')] }),
    animations: [{ name: 'prop', duration: 1, tracks: [{ name: 'prop_box.quaternion', times: new Float32Array([0]), values: new Float32Array([0, 0, 0, 1]) }] }],
  };
  assert.throws(() => retarget.compileClip(noMain), /missing_main_bones/);

  const flip = retarget.quatFromUnitVectors([1, 0, 0], [-1, 0, 0]);
  assert.ok(Math.abs(Math.hypot(...flip) - 1) < 1e-5);
  assert.deepEqual(retarget.quatNormalize([0, 0, 0, 0]), [0, 0, 0, 1]);
});
