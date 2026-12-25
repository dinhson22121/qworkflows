import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const presence = require('../../internal/platform/web/assets/static/companion-presence.js');

test('presence director enforces pauses, no consecutive glance repeats, angle and speed limits', () => {
  const dir = presence.createPresenceDirector({ seed: 42, maxEyeYaw: 0.25, maxEyePitch: 0.16 });
  let prev = dir.step(0.05);
  let lastBeh = prev.behaviour;
  let idleRun = 0;
  const idlePauses = [];
  const seen = new Set();
  for (let i = 0; i < 4000; i++) {
    const dt = 0.05;
    const cur = dir.step(dt);
    assert.ok(Math.abs(cur.eye[0]) <= 0.25 + 1e-6);
    assert.ok(Math.abs(cur.eye[1]) <= 0.16 + 1e-6);
    assert.ok(Math.abs(cur.head[0]) <= 0.4 + 1e-6);
    assert.ok(Math.abs(cur.head[1]) <= 0.2 + 1e-6);
    assert.ok(Math.abs(cur.head[2]) <= 0.16 + 1e-6);
    assert.ok(Math.abs(cur.neckYaw) <= 0.08 + 1e-6);
    assert.ok(Math.abs(cur.head[0] - prev.head[0]) <= 0.9 * dt + 1e-4);
    assert.ok(Math.abs(cur.eye[0] - prev.eye[0]) <= 3.5 * dt + 1e-4);
    assert.ok(cur.expressions.happy <= 0.55 && cur.expressions.sad <= 0.55);
    seen.add(cur.behaviour);
    if (cur.behaviour === 'idle') {
      idleRun += dt;
    } else if (lastBeh === 'idle' && idleRun > 0) {
      idlePauses.push(idleRun);
      idleRun = 0;
    }
    lastBeh = cur.behaviour;
    prev = cur;
  }
  assert.ok(seen.has('glance') && seen.has('lost') && seen.has('thinking'));
  assert.ok(idlePauses.length >= 3);
  idlePauses.forEach((p) => assert.ok(p >= 7.9 && p <= 25.2, `unexpected idle pause ${p}`));

  const d2 = presence.createPresenceDirector({ seed: 7 });
  const glanceTargets = [];
  for (let i = 0; i < 6; i++) {
    d2.trigger('glance');
    let sample = null;
    for (let k = 0; k < 20; k++) sample = d2.step(0.05);
    glanceTargets.push(`${sample.eye[0].toFixed(2)}:${sample.eye[1].toFixed(2)}`);
  }
  for (let i = 1; i < glanceTargets.length; i++) {
    assert.notEqual(glanceTargets[i], glanceTargets[i - 1]);
  }
});

test('presence director handles events, reduced motion, pause and applyPresenceToVrm', () => {
  const dir = presence.createPresenceDirector({ seed: 99 });
  dir.trigger('headpat');
  let p = null;
  for (let i = 0; i < 15; i++) p = dir.step(0.05);
  assert.equal(p.bodyClip, 'Idle_Loop');
  assert.ok(p.expressions.happy > 0.3 && p.expressions.happy <= 0.55);

  dir.setEvent('waiting');
  for (let i = 0; i < 15; i++) p = dir.step(0.05);
  assert.ok(p.expressions.sad > 0.3 && p.expressions.sad <= 0.55);

  dir.setEvent('finished');
  for (let i = 0; i < 15; i++) p = dir.step(0.05);
  assert.ok(p.expressions.happy > 0.3 && p.expressions.happy <= 0.55);

  dir.trigger('thinking');
  assert.equal(dir.step(0.05).bodyClip, 'Idle_FoldArms_Loop');

  dir.trigger('idle');
  assert.equal(dir.step(0.05).bodyClip, 'Idle_Loop');

  dir.setOptions({ reducedMotion: true });
  const rm = dir.step(0.05);
  assert.deepEqual(rm.eye, [0, 0]);
  assert.deepEqual(rm.head, [0, 0, 0]);

  dir.setOptions({ reducedMotion: false, paused: true });
  assert.equal(dir.step(0.05).blink, 0);

  const setExpr = {};
  const applied = {};
  const vrm = {
    humanoid: {
      getNormalizedBoneNode(name) {
        return { quaternion: { set(x, y, z, w) { applied[name] = [x, y, z, w]; } } };
      },
    },
    expressionManager: { setValue(k, v) { setExpr[k] = v; } },
    lookAt: { yaw: 0, pitch: 0 },
  };
  presence.applyPresenceToVrm(vrm, {
    bones: { head: [0, 0, 0, 1], neck: [0, 0, 0, 1], chest: [0, 0, 0, 1], leftShoulder: [0, 0, 0, 1], rightShoulder: [0, 0, 0, 1] },
    hipsOffset: [0, 0, 0],
  }, {
    eye: [0.1, -0.05],
    head: [0.05, -0.02, 0.03],
    neckYaw: 0.04,
    blink: 0.4,
    breath: 0.8,
    expressions: { happy: 0.3, sad: 0 },
  });
  assert.ok(applied.head && applied.neck && applied.chest);
  assert.equal(setExpr.blink, 0.4);
  assert.ok(Math.abs(vrm.lookAt.yaw - (0.1 * 180) / Math.PI) < 1e-4);
});
