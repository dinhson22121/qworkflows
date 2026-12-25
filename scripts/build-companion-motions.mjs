import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const retarget = require('../internal/platform/web/assets/static/companion-retarget.js');
const player = require('../internal/platform/web/assets/static/companion-player.js');

const DEFAULT_X1 = path.resolve('..', 'motions', 'x1', 'Animation Library[Standard]', 'Godot', 'AnimationLibrary_Godot_Standard.glb');
const DEFAULT_X2 = path.resolve('..', 'motions', 'x2', 'Universal Animation Library 2 [Standard]', 'Unreal-Godot', 'UAL2_Standard.glb');
const DEFAULT_OUT = path.resolve('internal', 'platform', 'web', 'assets', 'static', 'models', 'companion-motions.glb');

const CHOSEN = [
  { pack: 'x1', name: 'Idle_Loop' },
  { pack: 'x2', name: 'Idle_FoldArms_Loop' },
];

const SAMPLE_FPS = 20;
const STATIC_EPS = 1e-4;

function parseGlb(filePath) {
  const buf = fs.readFileSync(filePath);
  const jsonLen = buf.readUInt32LE(12);
  const json = JSON.parse(buf.subarray(20, 20 + jsonLen).toString('utf8'));
  const binOffset = 20 + jsonLen;
  const binLen = buf.readUInt32LE(binOffset);
  const bin = buf.subarray(binOffset + 8, binOffset + 8 + binLen);
  return { json, bin };
}

function readAccessor(glb, idx) {
  const acc = glb.json.accessors[idx];
  const bv = glb.json.bufferViews[acc.bufferView];
  const compCount = acc.type === 'SCALAR' ? 1 : acc.type === 'VEC3' ? 3 : 4;
  const byteOffset = (bv.byteOffset || 0) + (acc.byteOffset || 0);
  const total = acc.count * compCount;
  const out = new Float32Array(total);
  const stride = bv.byteStride || compCount * 4;
  for (let i = 0; i < acc.count; i++) {
    const base = byteOffset + i * stride;
    for (let k = 0; k < compCount; k++) {
      out[i * compCount + k] = glb.bin.readFloatLE(base + k * 4);
    }
  }
  return out;
}

function buildSceneTree(json) {
  const nodes = json.nodes.map((n, i) => ({
    name: n.name || `node_${i}`,
    position: n.translation || [0, 0, 0],
    quaternion: n.rotation || [0, 0, 0, 1],
    scale: n.scale || [1, 1, 1],
    children: [],
  }));
  json.nodes.forEach((n, i) => {
    (n.children || []).forEach((c) => {
      nodes[i].children.push(nodes[c]);
      nodes[c].parent = nodes[i];
    });
  });
  return { name: 'Root', position: [0, 0, 0], quaternion: [0, 0, 0, 1], scale: [1, 1, 1], children: nodes.filter((n) => !n.parent) };
}

function extractRawClip(glb, animName) {
  const anim = glb.json.animations.find((a) => a.name === animName);
  if (!anim) throw new Error(`Animation not found: ${animName}`);
  const tracks = [];
  let duration = 0;
  for (const ch of anim.channels) {
    const pathProp = ch.target.path;
    if (pathProp !== 'rotation' && pathProp !== 'translation') continue;
    const nodeName = glb.json.nodes[ch.target.node]?.name;
    if (!nodeName) continue;
    const sampler = anim.samplers[ch.sampler];
    const times = readAccessor(glb, sampler.input);
    const values = readAccessor(glb, sampler.output);
    const prop = pathProp === 'rotation' ? 'quaternion' : 'position';
    if (times.length > 0) duration = Math.max(duration, times[times.length - 1]);
    tracks.push({ name: `${nodeName}.${prop}`, times, values });
  }
  return retarget.compileClip({ scene: buildSceneTree(glb.json), animations: [{ name: animName, duration, tracks }] });
}

function isStaticTrack(values, stride) {
  for (let i = stride; i < values.length; i += stride) {
    let diff = 0;
    for (let k = 0; k < stride; k++) diff = Math.max(diff, Math.abs(values[i + k] - values[k]));
    if (diff > STATIC_EPS) return false;
  }
  return true;
}

function resampleTimes(duration) {
  const steps = Math.max(2, Math.round(duration * SAMPLE_FPS));
  const out = new Float32Array(steps + 1);
  for (let i = 0; i <= steps; i++) out[i] = (duration * i) / steps;
  return out;
}

function sampleCompiledClip(clip) {
  const times = resampleTimes(clip.duration);
  const boneTracks = {};
  for (const bone of Object.keys(clip.rotations)) {
    const vals = new Float32Array(times.length * 4);
    for (let i = 0; i < times.length; i++) {
      const f = player.sampleClip(clip, times[i], { loop: false, soften: false });
      const q = f.bones[bone];
      vals[i * 4] = q[0];
      vals[i * 4 + 1] = q[1];
      vals[i * 4 + 2] = q[2];
      vals[i * 4 + 3] = q[3];
    }
    boneTracks[bone] = isStaticTrack(vals, 4)
      ? { times: new Float32Array([0, clip.duration]), values: new Float32Array([...vals.slice(0, 4), ...vals.slice(0, 4)]) }
      : { times, values: vals };
  }
  let hipsPos = null;
  if (clip.hipsPosition) {
    const vals = new Float32Array(times.length * 3);
    const restY = clip.sourceRestHipsPos[1];
    for (let i = 0; i < times.length; i++) {
      const f = player.sampleClip(clip, times[i], { loop: false, inPlace: true, targetRestHipsY: restY, soften: false });
      vals[i * 3] = 0;
      vals[i * 3 + 1] = restY + f.hipsOffset[1];
      vals[i * 3 + 2] = 0;
    }
    hipsPos = isStaticTrack(vals, 3)
      ? { times: new Float32Array([0, clip.duration]), values: new Float32Array([...vals.slice(0, 3), ...vals.slice(0, 3)]) }
      : { times, values: vals };
  }
  return { name: clip.name, duration: clip.duration, restHipsY: clip.sourceRestHipsPos[1], boneTracks, hipsPos };
}

function buildGlb(sampledClips) {
  const boneNames = Array.from(new Set(sampledClips.flatMap((c) => Object.keys(c.boneTracks)))).sort();
  const restHipsY = sampledClips[0].restHipsY;
  const nodes = boneNames.map((name) => ({
    name,
    translation: name === 'hips' ? [0, restHipsY, 0] : [0, 0, 0],
    rotation: [0, 0, 0, 1],
  }));
  const nodeIndex = new Map(boneNames.map((n, i) => [n, i]));
  const humanBones = Object.fromEntries(boneNames.map((n, i) => [n, { node: i }]));

  const chunks = [];
  const bufferViews = [];
  const accessors = [];
  let byteLength = 0;

  function pushFloatArray(arr, type) {
    const raw = Buffer.from(arr.buffer, arr.byteOffset, arr.byteLength);
    const pad = (4 - (byteLength % 4)) % 4;
    if (pad) { chunks.push(Buffer.alloc(pad)); byteLength += pad; }
    const bvIdx = bufferViews.length;
    bufferViews.push({ buffer: 0, byteOffset: byteLength, byteLength: raw.length });
    chunks.push(raw);
    byteLength += raw.length;
    const comp = type === 'SCALAR' ? 1 : type === 'VEC3' ? 3 : 4;
    const acc = { bufferView: bvIdx, componentType: 5126, count: arr.length / comp, type };
    if (type === 'SCALAR') {
      acc.min = [arr[0]];
      acc.max = [arr[arr.length - 1]];
    }
    const idx = accessors.length;
    accessors.push(acc);
    return idx;
  }

  const animations = sampledClips.map((clip) => {
    const channels = [];
    const samplers = [];
    const fullTimesAcc = new Map();
    const getTimeAcc = (times) => {
      const key = `${times.length}:${times[times.length - 1]}`;
      if (!fullTimesAcc.has(key)) fullTimesAcc.set(key, pushFloatArray(times, 'SCALAR'));
      return fullTimesAcc.get(key);
    };
    for (const [bone, tr] of Object.entries(clip.boneTracks)) {
      const sIdx = samplers.length;
      samplers.push({ input: getTimeAcc(tr.times), interpolation: 'LINEAR', output: pushFloatArray(tr.values, 'VEC4') });
      channels.push({ sampler: sIdx, target: { node: nodeIndex.get(bone), path: 'rotation' } });
    }
    if (clip.hipsPos && nodeIndex.has('hips')) {
      const sIdx = samplers.length;
      samplers.push({ input: getTimeAcc(clip.hipsPos.times), interpolation: 'LINEAR', output: pushFloatArray(clip.hipsPos.values, 'VEC3') });
      channels.push({ sampler: sIdx, target: { node: nodeIndex.get('hips'), path: 'translation' } });
    }
    return { name: clip.name, channels, samplers };
  });

  const binPad = (4 - (byteLength % 4)) % 4;
  if (binPad) { chunks.push(Buffer.alloc(binPad)); byteLength += binPad; }
  const binBuf = Buffer.concat(chunks);

  const gltfJson = {
    asset: { version: '2.0', generator: 'qworkflows build-companion-motions' },
    extensionsUsed: ['VRMC_vrm_animation'],
    extensions: { VRMC_vrm_animation: { specVersion: '1.0', humanoid: { humanBones } } },
    scene: 0,
    scenes: [{ nodes: boneNames.map((_, i) => i) }],
    nodes,
    buffers: [{ byteLength: binBuf.length }],
    bufferViews,
    accessors,
    animations,
  };

  let jsonBuf = Buffer.from(JSON.stringify(gltfJson), 'utf8');
  const jsonPad = (4 - (jsonBuf.length % 4)) % 4;
  if (jsonPad) jsonBuf = Buffer.concat([jsonBuf, Buffer.alloc(jsonPad, 0x20)]);

  const header = Buffer.alloc(12);
  header.writeUInt32LE(0x46546c67, 0);
  header.writeUInt32LE(2, 4);
  header.writeUInt32LE(12 + 8 + jsonBuf.length + 8 + binBuf.length, 8);
  const jHead = Buffer.alloc(8);
  jHead.writeUInt32LE(jsonBuf.length, 0);
  jHead.writeUInt32LE(0x4e4f534a, 4);
  const bHead = Buffer.alloc(8);
  bHead.writeUInt32LE(binBuf.length, 0);
  bHead.writeUInt32LE(0x004e4942, 4);
  return Buffer.concat([header, jHead, jsonBuf, bHead, binBuf]);
}

const x1Path = process.argv[2] || DEFAULT_X1;
const x2Path = process.argv[3] || DEFAULT_X2;
const outPath = process.argv[4] || DEFAULT_OUT;

const packs = { x1: parseGlb(x1Path), x2: parseGlb(x2Path) };
const sampled = CHOSEN.map(({ pack, name }) => sampleCompiledClip(extractRawClip(packs[pack], name)));
const outBuf = buildGlb(sampled);
fs.mkdirSync(path.dirname(outPath), { recursive: true });
fs.writeFileSync(outPath, outBuf);
console.log(JSON.stringify({ outPath, bytes: outBuf.length, kb: +(outBuf.length / 1024).toFixed(1), clips: sampled.map((c) => c.name) }));
