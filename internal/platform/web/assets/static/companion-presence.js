(function (root) {
  'use strict';

  const retarget = root.QWCompanionRetarget ?? require('./companion-retarget.js');
  const player = root.QWCompanionPlayer ?? require('./companion-player.js');
  const { IDENTITY, quatMultiply, quatNormalize, quatFromAxisAngle } = retarget;
  const { blendWeight, applyToVrm } = player;

  const MAX_EXPRESSION = 0.55;
  const EXPR_FADE_RATE = 1 / 0.45;
  const MAX_EYE_YAW = 0.28;
  const MAX_EYE_PITCH = 0.2;
  const MAX_HEAD_YAW = 0.4;
  const MAX_HEAD_PITCH = 0.2;
  const MAX_HEAD_ROLL = 0.16;
  const MAX_NECK_YAW = 0.08;
  const MAX_EYE_SPEED = 3.5;
  const MAX_HEAD_SPEED = 0.9;
  const DEG = Math.PI / 180;

  const GLANCE_DIRS = Object.freeze([
    { name: 'left', side: 1, down: false },
    { name: 'right', side: -1, down: false },
    { name: 'down', side: 0.35, down: true },
  ]);

  function seededRng(seed) {
    let a = (seed >>> 0) || 1;
    return () => {
      a = (a + 0x6d2b79f5) >>> 0;
      let t = Math.imul(a ^ (a >>> 15), 1 | a);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function clamp(v, lo, hi) {
    return Math.min(hi, Math.max(lo, v));
  }

  function moveToward(cur, target, maxDelta) {
    const d = target - cur;
    return Math.abs(d) <= maxDelta ? target : cur + Math.sign(d) * maxDelta;
  }

  function pickBetween(rng, lo, hi) {
    return lo + rng() * (hi - lo);
  }

  function chooseBehaviourKind(rng) {
    const r = rng();
    if (r < 0.5) return 'glance';
    if (r < 0.8) return 'lost';
    return 'thinking';
  }

  function buildGlance(rng, lastGlance) {
    const choices = GLANCE_DIRS.filter((d) => d.name !== lastGlance);
    const dir = choices[Math.floor(rng() * choices.length)];
    const moveSec = pickBetween(rng, 0.5, 0.9);
    const holdSec = pickBetween(rng, 1.5, 4.0);
    const headDeg = dir.down ? pickBetween(rng, 4, 7) : pickBetween(rng, 12, 18);
    const neckDeg = dir.down ? 1.5 : pickBetween(rng, 2, 4);
    const eyeDeg = dir.down ? 4 : pickBetween(rng, 11, 14);
    return {
      kind: 'glance', dirName: dir.name, eyeLead: 0.1, moveSec, holdSec,
      duration: 0.1 + moveSec + holdSec + moveSec,
      eyeTarget: [dir.side * eyeDeg * DEG, dir.down ? -10 * DEG : -2 * DEG],
      headTarget: [dir.side * headDeg * DEG, dir.down ? -9 * DEG : -1.5 * DEG, dir.side * 2 * DEG],
      neckYaw: dir.side * neckDeg * DEG, lidDrop: 0, bodyClip: 'Idle_Loop',
    };
  }

  function buildBehaviour(kind, rng, lastGlance) {
    if (kind === 'glance') return buildGlance(rng, lastGlance);
    const side = rng() < 0.5 ? 1 : -1;
    if (kind === 'lost') {
      const holdSec = pickBetween(rng, 6.0, 12.0);
      return {
        kind: 'lost', dirName: '', eyeLead: 0.1, moveSec: 0.85, holdSec,
        duration: 0.1 + 0.85 + holdSec + 0.85,
        eyeTarget: [side * 12 * DEG, -6 * DEG],
        headTarget: [side * pickBetween(rng, 15, 22) * DEG, -pickBetween(rng, 6, 10) * DEG, side * 4.5 * DEG],
        neckYaw: side * 3 * DEG, lidDrop: 0.24, bodyClip: 'Idle_Loop',
      };
    }
    const holdSec = pickBetween(rng, 5.0, 10.0);
    return {
      kind: 'thinking', dirName: '', eyeLead: 0.1, moveSec: 0.7, holdSec,
      duration: 0.1 + 0.7 + holdSec + 0.7,
      eyeTarget: [side * 12 * DEG, 11 * DEG],
      headTarget: [side * 8 * DEG, 7 * DEG, side * pickBetween(rng, 5, 8) * DEG],
      neckYaw: side * 2 * DEG, lidDrop: 0.05, bodyClip: 'Idle_FoldArms_Loop',
    };
  }

  function evalBehaviourTargets(beh, elapsed) {
    if (!beh) return { eye: [0, 0], head: [0, 0, 0], neckYaw: 0, lidDrop: 0, bodyClip: 'Idle_Loop', returning: false };
    if (elapsed >= beh.eyeLead + beh.moveSec + beh.holdSec) {
      return { eye: [0, 0], head: [0, 0, 0], neckYaw: 0, lidDrop: 0, bodyClip: beh.bodyClip, returning: true };
    }
    const f = elapsed < beh.eyeLead ? 0 : blendWeight(elapsed - beh.eyeLead, beh.moveSec);
    return {
      eye: beh.eyeTarget,
      head: [beh.headTarget[0] * f, beh.headTarget[1] * f, beh.headTarget[2] * f],
      neckYaw: (beh.neckYaw ?? 0) * f,
      lidDrop: beh.lidDrop * f,
      bodyClip: beh.bodyClip,
      returning: false,
    };
  }

  function stepBlinkState(st, dt, rng, slowMode) {
    if (st.blinkPhase > 0) {
      st.blinkPhase += dt / (slowMode ? 0.28 : 0.16);
      if (st.blinkPhase >= 1) {
        st.blinkPhase = 0;
        if (st.doublePending) {
          st.doublePending = false;
          st.nextBlink = 0.12;
        } else {
          st.nextBlink = slowMode ? pickBetween(rng, 3.5, 6.0) : pickBetween(rng, 2.0, 6.0);
        }
      }
      return st.blinkPhase > 0 ? Math.sin(clamp(st.blinkPhase, 0, 1) * Math.PI) : 0;
    }
    st.nextBlink -= dt;
    if (st.nextBlink <= 0) {
      st.blinkPhase = 0.001;
      st.doublePending = !slowMode && rng() < 0.2;
    }
    return 0;
  }

  function stepBreathState(st, dt, rng) {
    if (st.breathPhase > 0) {
      st.breathPhase += dt / 2.4;
      if (st.breathPhase >= 1) {
        st.breathPhase = 0;
        st.nextBreath = pickBetween(rng, 18, 35);
        return 0;
      }
      const u = st.breathPhase < 0.45 ? st.breathPhase / 0.45 : (1 - st.breathPhase) / 0.55;
      return u * u * (3 - 2 * u);
    }
    st.nextBreath -= dt;
    if (st.nextBreath <= 0) st.breathPhase = 0.001;
    return 0;
  }

  function createPresenceDirector({ seed = 1337, maxEyeYaw = MAX_EYE_YAW, maxEyePitch = MAX_EYE_PITCH } = {}) {
    const rng = seededRng(seed);
    const st = {
      paused: false, reducedMotion: false, event: 'none', eventTimer: 0,
      behaviour: null, behElapsed: 0, returnBlinked: false,
      idleWait: pickBetween(rng, 8, 25), lastGlance: '',
      eye: [0, 0], head: [0, 0, 0], neckYaw: 0, lidDrop: 0,
      expr: { happy: 0, sad: 0 }, blinkPhase: 0, doublePending: false,
      nextBlink: pickBetween(rng, 2, 5), breathPhase: 0, nextBreath: pickBetween(rng, 16, 30),
    };

    function snapshot(blink, breath) {
      return {
        bodyClip: st.behaviour?.bodyClip ?? 'Idle_Loop',
        behaviour: st.event !== 'none' ? st.event : (st.behaviour?.kind ?? 'idle'),
        eye: [...st.eye], head: [...st.head], neckYaw: st.neckYaw,
        blink: clamp(Math.max(blink, st.lidDrop), 0, 1),
        breath, expressions: { happy: st.expr.happy, sad: st.expr.sad },
      };
    }

    function startBehaviour(kind) {
      st.event = 'none';
      st.eventTimer = 0;
      st.behaviour = buildBehaviour(kind, rng, st.lastGlance);
      if (kind === 'glance') st.lastGlance = st.behaviour.dirName;
      if (kind === 'lost' && st.breathPhase === 0) st.breathPhase = 0.001;
      st.behElapsed = 0;
      st.returnBlinked = false;
      if (Math.hypot(st.behaviour.eyeTarget[0] - st.eye[0], st.behaviour.eyeTarget[1] - st.eye[1]) > 0.14 && st.blinkPhase === 0) {
        st.blinkPhase = 0.001;
      }
    }

    function setEvent(name) {
      const valid = name === 'waiting' || name === 'failed' || name === 'finished' || name === 'headpat';
      st.event = valid ? name : 'none';
      st.eventTimer = name === 'failed' || name === 'finished' || name === 'headpat' ? 4.0 : 0;
      if (st.event !== 'none') st.behaviour = null;
    }

    function trigger(action) {
      if (action === 'glance' || action === 'lost' || action === 'thinking') { startBehaviour(action); return; }
      if (action === 'waiting' || action === 'failed' || action === 'finished' || action === 'headpat') { setEvent(action); return; }
      st.event = 'none';
      st.behaviour = null;
      st.idleWait = pickBetween(rng, 8, 25);
    }

    function setOptions({ paused, reducedMotion } = {}) {
      if (typeof paused === 'boolean') st.paused = paused;
      if (typeof reducedMotion === 'boolean') st.reducedMotion = reducedMotion;
    }

    function advancePose(tgt, dt) {
      st.eye[0] = moveToward(st.eye[0], clamp(tgt.eye[0], -maxEyeYaw, maxEyeYaw), MAX_EYE_SPEED * dt);
      st.eye[1] = moveToward(st.eye[1], clamp(tgt.eye[1], -maxEyePitch, maxEyePitch), MAX_EYE_SPEED * dt);
      st.head[0] = moveToward(st.head[0], clamp(tgt.head[0], -MAX_HEAD_YAW, MAX_HEAD_YAW), MAX_HEAD_SPEED * dt);
      st.head[1] = moveToward(st.head[1], clamp(tgt.head[1], -MAX_HEAD_PITCH, MAX_HEAD_PITCH), MAX_HEAD_SPEED * dt);
      st.head[2] = moveToward(st.head[2], clamp(tgt.head[2], -MAX_HEAD_ROLL, MAX_HEAD_ROLL), MAX_HEAD_SPEED * dt);
      st.neckYaw = moveToward(st.neckYaw, clamp(tgt.neckYaw ?? 0, -MAX_NECK_YAW, MAX_NECK_YAW), MAX_HEAD_SPEED * 0.5 * dt);
      st.lidDrop = moveToward(st.lidDrop, tgt.lidDrop, 0.8 * dt);
      st.expr.happy = moveToward(st.expr.happy, st.event === 'finished' || st.event === 'headpat' ? Math.min(0.45, MAX_EXPRESSION) : 0, EXPR_FADE_RATE * dt);
      st.expr.sad = moveToward(st.expr.sad, st.event === 'waiting' ? 0.45 : st.event === 'failed' ? 0.5 : 0, EXPR_FADE_RATE * dt);
    }

    function step(dtSec) {
      const dt = Number.isFinite(dtSec) && dtSec > 0 ? Math.min(dtSec, 0.25) : 0;
      if (st.paused || dt === 0) return snapshot(0, 0);
      const breath = stepBreathState(st, dt, rng);
      const blink = stepBlinkState(st, dt, rng, st.behaviour?.kind === 'lost' && !st.reducedMotion);
      if (st.reducedMotion) {
        st.behaviour = null; st.eye = [0, 0]; st.head = [0, 0, 0]; st.neckYaw = 0; st.lidDrop = 0; st.expr = { happy: 0, sad: 0 };
        return snapshot(blink, breath);
      }
      if (st.eventTimer > 0 && (st.eventTimer -= dt) <= 0) st.event = 'none';
      let tgt = { eye: [0, 0], head: [0, 0, 0], neckYaw: 0, lidDrop: 0 };
      if (st.event === 'none') {
        if (st.behaviour) {
          st.behElapsed += dt;
          tgt = evalBehaviourTargets(st.behaviour, st.behElapsed);
          if (st.behaviour.kind === 'lost' && tgt.returning && !st.returnBlinked) {
            st.returnBlinked = true;
            if (st.blinkPhase === 0) st.blinkPhase = 0.001;
          }
          if (st.behElapsed >= st.behaviour.duration) { st.behaviour = null; st.idleWait = pickBetween(rng, 8, 25); }
        } else if ((st.idleWait -= dt) <= 0) {
          startBehaviour(chooseBehaviourKind(rng));
        }
      }
      advancePose(tgt, dt);
      return snapshot(blink, breath);
    }

    return { step, trigger, setEvent, setOptions };
  }

  function applyPresenceToVrm(vrm, bodyFrame, presence, { baseHipsPos = null } = {}) {
    if (!vrm?.humanoid) return;
    const bones = { ...(bodyFrame?.bones || {}) };
    if (presence) {
      const addHead = quatNormalize(quatMultiply(
        quatMultiply(quatFromAxisAngle([0, 1, 0], presence.head[0]), quatFromAxisAngle([1, 0, 0], -presence.head[1])),
        quatFromAxisAngle([0, 0, 1], presence.head[2]),
      ));
      bones.head = quatNormalize(quatMultiply(bones.head ?? IDENTITY, addHead));
      if (presence.neckYaw) {
        const half = presence.neckYaw * 0.5;
        if (bones.neck) bones.neck = quatNormalize(quatMultiply(bones.neck, quatFromAxisAngle([0, 1, 0], half)));
        if (bones.chest) bones.chest = quatNormalize(quatMultiply(bones.chest, quatFromAxisAngle([0, 1, 0], half)));
      }
      if (presence.breath > 0) {
        const b = presence.breath;
        bones.chest = quatNormalize(quatMultiply(bones.chest ?? IDENTITY, quatFromAxisAngle([1, 0, 0], -0.028 * b)));
        if (bones.leftShoulder) bones.leftShoulder = quatNormalize(quatMultiply(bones.leftShoulder, quatFromAxisAngle([0, 0, 1], 0.035 * b)));
        if (bones.rightShoulder) bones.rightShoulder = quatNormalize(quatMultiply(bones.rightShoulder, quatFromAxisAngle([0, 0, 1], -0.035 * b)));
      }
      vrm.expressionManager?.setValue?.('blink', presence.blink);
      vrm.expressionManager?.setValue?.('happy', presence.expressions.happy);
      vrm.expressionManager?.setValue?.('sad', presence.expressions.sad);
      if (vrm.lookAt) {
        vrm.lookAt.yaw = (presence.eye[0] * 180) / Math.PI;
        vrm.lookAt.pitch = (presence.eye[1] * 180) / Math.PI;
      }
    }
    applyToVrm(vrm, { bones, hipsOffset: bodyFrame?.hipsOffset ?? [0, 0, 0] }, { baseHipsPos });
  }

  const api = { createPresenceDirector, applyPresenceToVrm };
  root.QWCompanionPresence = api;
  if (typeof module === 'object' && module.exports) module.exports = api;
}(typeof globalThis !== 'undefined' ? globalThis : this));
