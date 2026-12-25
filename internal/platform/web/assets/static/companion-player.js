(function (root) {
  'use strict';

  const retarget = root.QWCompanionRetarget ?? require('./companion-retarget.js');
  const { IDENTITY, isUpperBodyBone, quatMultiply, quatNormalize, quatFromAxisAngle, quatSlerp } = retarget;

  const DEFAULT_BLEND_SEC = 0.3;
  const LOOP_SEAM_SEC = 0.08;
  const WARMUP_SEC = 1.0;
  const WARMUP_STEP_SEC = 1 / 60;
  const RELAXED_FINGER_CURL = Object.freeze([0.14, 0.2, 0.26, 0.32]);
  const FINGER_GROUPS = Object.freeze(['Index', 'Middle', 'Ring', 'Little']);
  const ARM_INWARD_RAD = (4 * Math.PI) / 180;

  function blendWeight(elapsedSec, blendSec = DEFAULT_BLEND_SEC) {
    if (!Number.isFinite(blendSec) || blendSec <= 0) return 1;
    const u = Math.min(Math.max(elapsedSec / blendSec, 0), 1);
    return u * u * (3 - 2 * u);
  }

  function scaleHipsOffset(worldDelta, sourceRestHipsY, targetRestHipsY, inPlace = true) {
    const scale = sourceRestHipsY > 1e-4 && targetRestHipsY > 1e-4 ? targetRestHipsY / sourceRestHipsY : 1;
    return [
      inPlace ? 0 : worldDelta[0] * scale,
      worldDelta[1] * scale,
      inPlace ? 0 : worldDelta[2] * scale,
    ];
  }

  function findSegment(times, t) {
    const last = times.length - 1;
    if (last <= 0 || t <= times[0]) return [0, 0, 0];
    if (t >= times[last]) return [last, last, 0];
    let lo = 0;
    let hi = last;
    while (lo + 1 < hi) {
      const mid = (lo + hi) >> 1;
      if (times[mid] <= t) lo = mid;
      else hi = mid;
    }
    const span = times[hi] - times[lo];
    return [lo, hi, span > 0 ? (t - times[lo]) / span : 0];
  }

  function applySoftStyle(bones, clipName) {
    const out = { ...bones };
    if (out.leftUpperArm) out.leftUpperArm = quatNormalize(quatMultiply(out.leftUpperArm, quatFromAxisAngle([0, 0, 1], -ARM_INWARD_RAD)));
    if (out.rightUpperArm) out.rightUpperArm = quatNormalize(quatMultiply(out.rightUpperArm, quatFromAxisAngle([0, 0, 1], ARM_INWARD_RAD)));
    if (clipName === 'Idle_Loop') {
      for (const side of ['left', 'right']) {
        const dir = side === 'left' ? -1 : 1;
        FINGER_GROUPS.forEach((f, idx) => {
          const z = RELAXED_FINGER_CURL[idx] * dir;
          if (out[`${side}${f}Proximal`]) out[`${side}${f}Proximal`] = quatFromAxisAngle([0, 0, 1], z);
          if (out[`${side}${f}Intermediate`]) out[`${side}${f}Intermediate`] = quatFromAxisAngle([0, 0, 1], z * 0.9);
          if (out[`${side}${f}Distal`]) out[`${side}${f}Distal`] = quatFromAxisAngle([0, 0, 1], z * 0.6);
        });
      }
    }
    return out;
  }

  function sampleQuatTrack(track, t, duration, loop) {
    const [i0, i1, alpha] = findSegment(track.times, t);
    const v = track.values;
    const q0 = [v[i0 * 4], v[i0 * 4 + 1], v[i0 * 4 + 2], v[i0 * 4 + 3]];
    const sampled = i0 === i1 ? q0 : quatSlerp(q0, [v[i1 * 4], v[i1 * 4 + 1], v[i1 * 4 + 2], v[i1 * 4 + 3]], alpha);
    if (loop && duration > LOOP_SEAM_SEC * 2 && t > duration - LOOP_SEAM_SEC) {
      const w = blendWeight(t - (duration - LOOP_SEAM_SEC), LOOP_SEAM_SEC);
      return quatSlerp(sampled, [v[0], v[1], v[2], v[3]], w);
    }
    return sampled;
  }

  function sampleVec3Track(track, t) {
    const [i0, i1, alpha] = findSegment(track.times, t);
    const v = track.values;
    const a = i0 * 3;
    const b = i1 * 3;
    return [v[a] + (v[b] - v[a]) * alpha, v[a + 1] + (v[b + 1] - v[a + 1]) * alpha, v[a + 2] + (v[b + 2] - v[a + 2]) * alpha];
  }

  function wrapTime(timeSec, duration, loop) {
    if (duration <= 0) return 0;
    if (!loop) return Math.min(Math.max(timeSec, 0), duration);
    return ((timeSec % duration) + duration) % duration;
  }

  function sampleClip(clip, timeSec, { loop = true, upperBodyOnly = false, inPlace = true, targetRestHipsY = 0, soften = false } = {}) {
    const t = wrapTime(timeSec, clip.duration, loop);
    let bones = {};
    for (const [vrmBone, track] of Object.entries(clip.rotations)) {
      if (upperBodyOnly && !isUpperBodyBone(vrmBone)) continue;
      bones[vrmBone] = sampleQuatTrack(track, t, clip.duration, loop);
    }
    if (soften) bones = applySoftStyle(bones, clip.name);
    let hipsOffset = [0, 0, 0];
    if (!upperBodyOnly && clip.hipsPosition) {
      const delta = sampleVec3Track(clip.hipsPosition, t);
      hipsOffset = scaleHipsOffset(delta, clip.sourceRestHipsPos[1], targetRestHipsY, inPlace);
    }
    return { bones, hipsOffset, timeSec: t };
  }

  function blendFrames(fromFrame, toFrame, weight) {
    const bones = {};
    const names = new Set([...Object.keys(fromFrame.bones), ...Object.keys(toFrame.bones)]);
    for (const name of names) {
      bones[name] = quatSlerp(fromFrame.bones[name] ?? IDENTITY, toFrame.bones[name] ?? IDENTITY, weight);
    }
    const hipsOffset = [
      fromFrame.hipsOffset[0] + (toFrame.hipsOffset[0] - fromFrame.hipsOffset[0]) * weight,
      fromFrame.hipsOffset[1] + (toFrame.hipsOffset[1] - fromFrame.hipsOffset[1]) * weight,
      fromFrame.hipsOffset[2] + (toFrame.hipsOffset[2] - fromFrame.hipsOffset[2]) * weight,
    ];
    return { bones, hipsOffset };
  }

  function createPlayer({ targetRestHipsY = 0 } = {}) {
    let active = null;
    let previous = null;
    let blendElapsed = 0;
    let blendDuration = 0;
    let lastFrame = null;

    function play(clip, { loop = true, blendSec = DEFAULT_BLEND_SEC, upperBodyOnly = false, inPlace = true, soften = true } = {}) {
      previous = lastFrame;
      blendElapsed = 0;
      blendDuration = previous && blendSec > 0 ? blendSec : 0;
      active = { clip, loop, upperBodyOnly, inPlace, soften, timeSec: 0 };
    }

    function stop() {
      active = null;
      previous = null;
      lastFrame = null;
    }

    function step(dtSec) {
      if (!active) return { bones: {}, hipsOffset: [0, 0, 0], active: false, done: true, timeSec: 0 };
      const dt = Number.isFinite(dtSec) && dtSec > 0 ? dtSec : 0;
      active.timeSec += dt;
      const raw = sampleClip(active.clip, active.timeSec, {
        loop: active.loop, upperBodyOnly: active.upperBodyOnly, inPlace: active.inPlace, soften: active.soften, targetRestHipsY,
      });
      let frame = raw;
      if (previous && blendDuration > 0) {
        blendElapsed += dt;
        const w = blendWeight(blendElapsed, blendDuration);
        frame = { ...blendFrames(previous, raw, w), timeSec: raw.timeSec };
        if (w >= 1) { previous = null; blendDuration = 0; }
      }
      lastFrame = frame;
      const done = !active.loop && active.timeSec >= active.clip.duration;
      return { bones: frame.bones, hipsOffset: frame.hipsOffset, active: true, done, timeSec: raw.timeSec };
    }

    return { play, stop, step };
  }

  function applyToVrm(vrm, frame, { baseHipsPos = null } = {}) {
    if (!vrm?.humanoid || !frame?.bones) return;
    for (const [name, q] of Object.entries(frame.bones)) {
      vrm.humanoid.getNormalizedBoneNode?.(name)?.quaternion?.set?.(q[0], q[1], q[2], q[3]);
    }
    if (baseHipsPos && frame.hipsOffset) {
      vrm.humanoid.getNormalizedBoneNode?.('hips')?.position?.set?.(
        baseHipsPos[0] + frame.hipsOffset[0],
        baseHipsPos[1] + frame.hipsOffset[1],
        baseHipsPos[2] + frame.hipsOffset[2],
      );
    }
  }

  function warmUpVrm(vrm, frame, { durationSec = WARMUP_SEC, stepSec = WARMUP_STEP_SEC, baseHipsPos = null } = {}) {
    if (!vrm) return;
    applyToVrm(vrm, frame, { baseHipsPos });
    const dt = stepSec > 0 ? stepSec : WARMUP_STEP_SEC;
    const steps = Math.max(1, Math.round(Math.max(durationSec, 0) / dt));
    for (let i = 0; i < steps; i++) vrm.update?.(dt);
  }

  const api = {
    DEFAULT_BLEND_SEC, LOOP_SEAM_SEC, WARMUP_SEC,
    blendWeight, scaleHipsOffset, applySoftStyle, sampleClip, blendFrames,
    createPlayer, applyToVrm, warmUpVrm,
  };
  root.QWCompanionPlayer = api;
  if (typeof module === 'object' && module.exports) module.exports = api;
}(typeof globalThis !== 'undefined' ? globalThis : this));
