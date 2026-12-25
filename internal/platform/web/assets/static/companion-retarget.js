(function (root) {
  'use strict';

  const IDENTITY = Object.freeze([0, 0, 0, 1]);
  const ZERO_VEC = Object.freeze([0, 0, 0]);
  const QUAT_NORM_TOL = 0.05;
  const QUAT_ZERO_EPS = 1e-6;

  const LIMITS = Object.freeze({
    maxBytes: 10 * 1024 * 1024,
    maxTracks: 256,
    maxKeysPerTrack: 20000,
    maxTotalKeys: 200000,
  });

  const LOWER_BODY_BONES = new Set([
    'hips', 'leftUpperLeg', 'rightUpperLeg', 'leftLowerLeg', 'rightLowerLeg',
    'leftFoot', 'rightFoot', 'leftToes', 'rightToes',
  ]);

  const VRM_BONES = Object.freeze([
    'hips', 'spine', 'chest', 'upperChest', 'neck', 'head',
    'leftShoulder', 'leftUpperArm', 'leftLowerArm', 'leftHand',
    'rightShoulder', 'rightUpperArm', 'rightLowerArm', 'rightHand',
    'leftUpperLeg', 'leftLowerLeg', 'leftFoot', 'leftToes',
    'rightUpperLeg', 'rightLowerLeg', 'rightFoot', 'rightToes',
    'leftThumbMetacarpal', 'leftThumbProximal', 'leftThumbDistal',
    'leftIndexProximal', 'leftIndexIntermediate', 'leftIndexDistal',
    'leftMiddleProximal', 'leftMiddleIntermediate', 'leftMiddleDistal',
    'leftRingProximal', 'leftRingIntermediate', 'leftRingDistal',
    'leftLittleProximal', 'leftLittleIntermediate', 'leftLittleDistal',
    'rightThumbMetacarpal', 'rightThumbProximal', 'rightThumbDistal',
    'rightIndexProximal', 'rightIndexIntermediate', 'rightIndexDistal',
    'rightMiddleProximal', 'rightMiddleIntermediate', 'rightMiddleDistal',
    'rightRingProximal', 'rightRingIntermediate', 'rightRingDistal',
    'rightLittleProximal', 'rightLittleIntermediate', 'rightLittleDistal',
  ]);

  const VRM_LOWER = new Map(VRM_BONES.map((name) => [name.toLowerCase(), name]));

  const UNREAL_BONES = Object.freeze({
    pelvis: 'hips', hips: 'hips',
    spine_01: 'spine', spine1: 'spine', spine001: 'spine',
    spine_02: 'chest', spine2: 'chest', spine002: 'chest',
    spine_03: 'upperChest', spine3: 'upperChest', spine003: 'upperChest',
    neck_01: 'neck', neck: 'neck', head: 'head',
    clavicle_l: 'leftShoulder', shoulder_l: 'leftShoulder', shoulderl: 'leftShoulder',
    upperarm_l: 'leftUpperArm', upper_arm_l: 'leftUpperArm', upper_arml: 'leftUpperArm',
    lowerarm_l: 'leftLowerArm', forearm_l: 'leftLowerArm', forearml: 'leftLowerArm',
    hand_l: 'leftHand', handl: 'leftHand',
    clavicle_r: 'rightShoulder', shoulder_r: 'rightShoulder', shoulderr: 'rightShoulder',
    upperarm_r: 'rightUpperArm', upper_arm_r: 'rightUpperArm', upper_armr: 'rightUpperArm',
    lowerarm_r: 'rightLowerArm', forearm_r: 'rightLowerArm', forearmr: 'rightLowerArm',
    hand_r: 'rightHand', handr: 'rightHand',
    thigh_l: 'leftUpperLeg', thighl: 'leftUpperLeg',
    calf_l: 'leftLowerLeg', shin_l: 'leftLowerLeg', shinl: 'leftLowerLeg',
    foot_l: 'leftFoot', footl: 'leftFoot', ball_l: 'leftToes', toe_l: 'leftToes', toel: 'leftToes',
    thigh_r: 'rightUpperLeg', thighr: 'rightUpperLeg',
    calf_r: 'rightLowerLeg', shin_r: 'rightLowerLeg', shinr: 'rightLowerLeg',
    foot_r: 'rightFoot', footr: 'rightFoot', ball_r: 'rightToes', toe_r: 'rightToes', toer: 'rightToes',
  });

  const FINGER_MAP = Object.freeze({
    thumb: ['ThumbMetacarpal', 'ThumbProximal', 'ThumbDistal'],
    index: ['IndexProximal', 'IndexIntermediate', 'IndexDistal'],
    middle: ['MiddleProximal', 'MiddleIntermediate', 'MiddleDistal'],
    ring: ['RingProximal', 'RingIntermediate', 'RingDistal'],
    pinky: ['LittleProximal', 'LittleIntermediate', 'LittleDistal'],
    little: ['LittleProximal', 'LittleIntermediate', 'LittleDistal'],
  });

  const CANONICAL_DIR = Object.freeze({
    leftUpperArm: { child: 'leftLowerArm', dir: [1, 0, 0] },
    leftLowerArm: { child: 'leftHand', dir: [1, 0, 0] },
    rightUpperArm: { child: 'rightLowerArm', dir: [-1, 0, 0] },
    rightLowerArm: { child: 'rightHand', dir: [-1, 0, 0] },
  });

  const VRM_PARENT = Object.freeze({
    spine: 'hips', chest: 'spine', upperChest: 'chest', neck: 'upperChest', head: 'neck',
    leftShoulder: 'upperChest', leftUpperArm: 'leftShoulder', leftLowerArm: 'leftUpperArm', leftHand: 'leftLowerArm',
    rightShoulder: 'upperChest', rightUpperArm: 'rightShoulder', rightLowerArm: 'rightUpperArm', rightHand: 'rightLowerArm',
    leftUpperLeg: 'hips', leftLowerLeg: 'leftUpperLeg', leftFoot: 'leftLowerLeg', leftToes: 'leftFoot',
    rightUpperLeg: 'hips', rightLowerLeg: 'rightUpperLeg', rightFoot: 'rightLowerLeg', rightToes: 'rightFoot',
  });

  function stripBonePrefix(raw) {
    const trimmed = String(raw || '').trim();
    const afterColon = trimmed.includes(':') ? trimmed.slice(trimmed.lastIndexOf(':') + 1) : trimmed;
    const afterPipe = afterColon.includes('|') ? afterColon.slice(afterColon.lastIndexOf('|') + 1) : afterColon;
    return afterPipe.replace(/^(def-|org-|mch-|jnt_|bip01_|valvebiped\.)/i, '');
  }

  function mapFingerName(lower) {
    const match = lower.match(/^(?:f_)?(thumb|index|middle|ring|pinky|little)[_.]?0?([123])[_.]?([lr])$/);
    if (!match) return null;
    const side = match[3] === 'l' ? 'left' : 'right';
    return `${side}${FINGER_MAP[match[1]][Number(match[2]) - 1]}`;
  }

  function mapBoneName(rawName) {
    if (!rawName || typeof rawName !== 'string') return null;
    const lower = stripBonePrefix(rawName).toLowerCase();
    if (VRM_LOWER.has(lower)) return VRM_LOWER.get(lower);
    const noDots = lower.replace(/\./g, '');
    if (Object.prototype.hasOwnProperty.call(UNREAL_BONES, noDots)) return UNREAL_BONES[noDots];
    return mapFingerName(noDots);
  }

  function isUpperBodyBone(vrmBone) {
    return !LOWER_BODY_BONES.has(vrmBone);
  }

  function quatMultiply(a, b) {
    return [
      a[3] * b[0] + a[0] * b[3] + a[1] * b[2] - a[2] * b[1],
      a[3] * b[1] - a[0] * b[2] + a[1] * b[3] + a[2] * b[0],
      a[3] * b[2] + a[0] * b[1] - a[1] * b[0] + a[2] * b[3],
      a[3] * b[3] - a[0] * b[0] - a[1] * b[1] - a[2] * b[2],
    ];
  }

  function quatConjugate(q) {
    return [-q[0], -q[1], -q[2], q[3]];
  }

  function quatNormalize(q) {
    const len = Math.hypot(q[0], q[1], q[2], q[3]);
    if (!Number.isFinite(len) || len < QUAT_ZERO_EPS) return [...IDENTITY];
    return [q[0] / len, q[1] / len, q[2] / len, q[3] / len];
  }

  function quatFromAxisAngle(axis, rad) {
    const s = Math.sin(rad / 2);
    return [axis[0] * s, axis[1] * s, axis[2] * s, Math.cos(rad / 2)];
  }

  function quatSlerp(from, to, weight) {
    const t = Math.min(Math.max(weight, 0), 1);
    let dot = from[0] * to[0] + from[1] * to[1] + from[2] * to[2] + from[3] * to[3];
    const sign = dot < 0 ? -1 : 1;
    dot *= sign;
    let a = 1 - t;
    let b = t;
    if (dot < 0.9995) {
      const theta = Math.acos(Math.min(dot, 1));
      const sinTheta = Math.sin(theta);
      a = Math.sin(a * theta) / sinTheta;
      b = Math.sin(b * theta) / sinTheta;
    }
    return quatNormalize([
      from[0] * a + to[0] * sign * b,
      from[1] * a + to[1] * sign * b,
      from[2] * a + to[2] * sign * b,
      from[3] * a + to[3] * sign * b,
    ]);
  }

  function rotateVec(v, q) {
    const p = quatMultiply(quatMultiply(q, [v[0], v[1], v[2], 0]), quatConjugate(q));
    return [p[0], p[1], p[2]];
  }

  function quatFromUnitVectors(from, to) {
    const dot = from[0] * to[0] + from[1] * to[1] + from[2] * to[2];
    if (dot < -0.999999) {
      const axis = Math.abs(from[0]) < 0.9 ? [1, 0, 0] : [0, 1, 0];
      return quatNormalize([
        from[1] * axis[2] - from[2] * axis[1],
        from[2] * axis[0] - from[0] * axis[2],
        from[0] * axis[1] - from[1] * axis[0],
        0,
      ]);
    }
    return quatNormalize([
      from[1] * to[2] - from[2] * to[1],
      from[2] * to[0] - from[0] * to[2],
      from[0] * to[1] - from[1] * to[0],
      1 + dot,
    ]);
  }

  function normalizeRotation(localQuat, restParentWorld, restWorld, parentRestOffset, boneRestOffset) {
    const deltaWorld = quatMultiply(quatMultiply(restParentWorld, localQuat), quatConjugate(restWorld));
    return quatNormalize(quatMultiply(quatMultiply(quatConjugate(parentRestOffset), deltaWorld), boneRestOffset));
  }

  function readVec3(obj, def = 0) {
    if (!obj) return [def, def, def];
    if (Array.isArray(obj)) return [obj[0] ?? def, obj[1] ?? def, obj[2] ?? def];
    return [obj.x ?? def, obj.y ?? def, obj.z ?? def];
  }

  function readQuat(obj) {
    if (!obj) return [...IDENTITY];
    if (Array.isArray(obj)) return quatNormalize([obj[0] ?? 0, obj[1] ?? 0, obj[2] ?? 0, obj[3] ?? 1]);
    return quatNormalize([obj.x ?? 0, obj.y ?? 0, obj.z ?? 0, obj.w ?? 1]);
  }

  function collectSceneNodes(scene) {
    const byName = new Map();
    const walk = (node, pQuat, pPos, pScale) => {
      if (!node) return;
      const localPos = readVec3(node.position ?? node.translation, 0);
      const localQuat = readQuat(node.quaternion ?? node.rotation);
      const localScale = readVec3(node.scale, 1);
      const rot = rotateVec([localPos[0] * pScale[0], localPos[1] * pScale[1], localPos[2] * pScale[2]], pQuat);
      const worldPos = [pPos[0] + rot[0], pPos[1] + rot[1], pPos[2] + rot[2]];
      const worldQuat = quatNormalize(quatMultiply(pQuat, localQuat));
      const worldScale = [pScale[0] * localScale[0], pScale[1] * localScale[1], pScale[2] * localScale[2]];
      if (node.name && !byName.has(node.name)) {
        const entry = { name: node.name, localPos, localQuat, worldQuat, parentWorldQuat: pQuat, parentWorldScale: pScale, worldPos };
        byName.set(node.name, entry);
        const san = node.name.replace(/\./g, '');
        if (san !== node.name && !byName.has(san)) byName.set(san, entry);
      }
      (node.children || []).forEach((child) => walk(child, worldQuat, worldPos, worldScale));
    };
    walk(scene, IDENTITY, ZERO_VEC, [1, 1, 1]);
    return byName;
  }

  function extractVrmaBoneMap(gltf) {
    const json = gltf?.parser?.json ?? gltf;
    const humanBones = json?.extensions?.VRMC_vrm_animation?.humanoid?.humanBones;
    const nodes = json?.nodes;
    if (!humanBones || !Array.isArray(nodes)) return null;
    const byNodeName = new Map();
    for (const [vrmName, entry] of Object.entries(humanBones)) {
      const nodeName = Number.isInteger(entry?.node) ? nodes[entry.node]?.name : null;
      if (nodeName) byNodeName.set(nodeName, vrmName);
    }
    return byNodeName.size > 0 ? byNodeName : null;
  }

  function computeRestOffsets(vrmToNode, isVrma) {
    const offsets = new Map();
    if (isVrma) return offsets;
    for (const [vrmBone, spec] of Object.entries(CANONICAL_DIR)) {
      const boneNode = vrmToNode.get(vrmBone);
      const childNode = vrmToNode.get(spec.child);
      if (!boneNode || !childNode) continue;
      const dx = childNode.worldPos[0] - boneNode.worldPos[0];
      const dy = childNode.worldPos[1] - boneNode.worldPos[1];
      const dz = childNode.worldPos[2] - boneNode.worldPos[2];
      const len = Math.hypot(dx, dy, dz);
      if (len >= 1e-4) offsets.set(vrmBone, quatFromUnitVectors(spec.dir, [dx / len, dy / len, dz / len]));
    }
    return offsets;
  }

  function parentRestOffsetOf(vrmBone, offsets) {
    let cur = VRM_PARENT[vrmBone];
    while (cur) {
      if (offsets.has(cur)) return offsets.get(cur);
      cur = VRM_PARENT[cur];
    }
    return IDENTITY;
  }

  function validateTimes(times) {
    if (!times || times.length === 0) throw new Error('invalid_number: empty times');
    for (let i = 0; i < times.length; i++) {
      const t = times[i];
      if (!Number.isFinite(t) || t < 0) throw new Error('invalid_number: non-finite or negative time');
      if (i > 0 && t < times[i - 1]) throw new Error('unsorted_times: track times are not sorted');
    }
  }

  function validateValues(values, stride, count, isQuat) {
    if (!values || values.length < count * stride) throw new Error('invalid_number: truncated track values');
    for (let i = 0; i < count; i++) {
      const base = i * stride;
      for (let k = 0; k < stride; k++) {
        if (!Number.isFinite(values[base + k])) throw new Error('invalid_number: non-finite track value');
      }
      if (isQuat) {
        const len = Math.hypot(values[base], values[base + 1], values[base + 2], values[base + 3]);
        if (len < QUAT_ZERO_EPS) throw new Error('zero_quaternion: zero-length quaternion');
        if (Math.abs(len - 1) > QUAT_NORM_TOL) throw new Error('unnormalised_quaternion: quaternion length out of range');
      }
    }
  }

  function checkLimits(gltf, options) {
    if (options?.byteLength > LIMITS.maxBytes) throw new Error('file_too_large: exceeds maximum byte size');
    const list = gltf?.animations;
    const anim = Array.isArray(list) ? (options?.animationName ? list.find((a) => a?.name === options.animationName) : list[options?.animationIndex ?? 0]) : null;
    if (!anim || !Array.isArray(anim.tracks) || anim.tracks.length === 0) throw new Error('no_animation: glTF contains no animation tracks');
    if (anim.tracks.length > LIMITS.maxTracks) throw new Error('too_many_tracks: exceeds track limit');
    let totalKeys = 0;
    for (const track of anim.tracks) {
      const count = track?.times?.length ?? 0;
      if (count > LIMITS.maxKeysPerTrack) throw new Error('too_many_keys: track exceeds key limit');
      totalKeys += count;
      if (totalKeys > LIMITS.maxTotalKeys) throw new Error('too_many_keys: animation exceeds total key limit');
    }
    return anim;
  }

  function buildQuatTrack(track, info, parentOffset, boneOffset) {
    const count = track.times.length;
    validateTimes(track.times);
    validateValues(track.values, 4, count, true);
    const out = new Float32Array(count * 4);
    for (let i = 0; i < count; i++) {
      const b = i * 4;
      const raw = quatNormalize([track.values[b], track.values[b + 1], track.values[b + 2], track.values[b + 3]]);
      const norm = normalizeRotation(raw, info.parentWorldQuat, info.worldQuat, parentOffset, boneOffset);
      out.set(norm, b);
    }
    return { times: Float32Array.from(track.times), values: out };
  }

  function buildPosTrack(track, info) {
    const count = track.times.length;
    validateTimes(track.times);
    validateValues(track.values, 3, count, false);
    const out = new Float32Array(count * 3);
    const rest = info.localPos ?? ZERO_VEC;
    const pScale = info.parentWorldScale ?? [1, 1, 1];
    const pQuat = info.parentWorldQuat ?? IDENTITY;
    for (let i = 0; i < count; i++) {
      const b = i * 3;
      const dl = [(track.values[b] - rest[0]) * pScale[0], (track.values[b + 1] - rest[1]) * pScale[1], (track.values[b + 2] - rest[2]) * pScale[2]];
      out.set(rotateVec(dl, pQuat), b);
    }
    return { times: Float32Array.from(track.times), values: out };
  }

  function compileClip(gltf, options = {}) {
    const anim = checkLimits(gltf, options);
    const nodes = collectSceneNodes(gltf.scene);
    const vrmaMap = extractVrmaBoneMap(gltf);
    const vrmToNode = new Map();
    for (const [nodeName, info] of nodes.entries()) {
      const vrmBone = vrmaMap ? (vrmaMap.get(nodeName) ?? null) : mapBoneName(nodeName);
      if (vrmBone && !vrmToNode.has(vrmBone)) vrmToNode.set(vrmBone, info);
    }
    const restOffsets = computeRestOffsets(vrmToNode, Boolean(vrmaMap));
    const rotations = {};
    const unknownSet = new Set();
    let hipsPosition = null;
    let duration = Number.isFinite(anim.duration) && anim.duration > 0 ? anim.duration : 0;

    for (const track of anim.tracks) {
      const dot = String(track.name || '').lastIndexOf('.');
      const nodeName = dot > 0 ? track.name.slice(0, dot) : String(track.name || '');
      const prop = dot > 0 ? track.name.slice(dot + 1) : '';
      const vrmBone = vrmaMap ? (vrmaMap.get(nodeName) ?? null) : mapBoneName(nodeName);
      if (!vrmBone) {
        if (nodeName) unknownSet.add(nodeName);
        continue;
      }
      const info = nodes.get(nodeName) ?? { parentWorldQuat: IDENTITY, worldQuat: IDENTITY, worldPos: ZERO_VEC };
      if (prop === 'quaternion') {
        const compiled = buildQuatTrack(track, info, parentRestOffsetOf(vrmBone, restOffsets), restOffsets.get(vrmBone) ?? IDENTITY);
        rotations[vrmBone] = compiled;
        duration = Math.max(duration, compiled.times[compiled.times.length - 1]);
      } else if (prop === 'position' && vrmBone === 'hips') {
        hipsPosition = buildPosTrack(track, info);
        duration = Math.max(duration, hipsPosition.times[hipsPosition.times.length - 1]);
      }
    }

    const hasArm = Object.prototype.hasOwnProperty.call(rotations, 'leftUpperArm') || Object.prototype.hasOwnProperty.call(rotations, 'rightUpperArm');
    if (!Object.prototype.hasOwnProperty.call(rotations, 'hips') || !Object.prototype.hasOwnProperty.call(rotations, 'spine') || !hasArm) {
      throw new Error('missing_main_bones: animation lacks required hips, spine, and arm tracks');
    }
    const hipsNode = vrmToNode.get('hips');
    return Object.freeze({
      name: anim.name || 'recorded',
      format: vrmaMap ? 'vrma' : 'humanoid-glb',
      duration,
      sourceRestHipsPos: hipsNode ? hipsNode.worldPos : [...ZERO_VEC],
      rotations,
      hipsPosition,
      unknownBones: Array.from(unknownSet).sort(),
    });
  }

  const api = {
    IDENTITY, ZERO_VEC, LIMITS,
    mapBoneName, isUpperBodyBone,
    quatMultiply, quatConjugate, quatNormalize, quatFromAxisAngle, quatSlerp, quatFromUnitVectors,
    normalizeRotation, compileClip,
  };
  root.QWCompanionRetarget = api;
  if (typeof module === 'object' && module.exports) module.exports = api;
}(typeof globalThis !== 'undefined' ? globalThis : this));
