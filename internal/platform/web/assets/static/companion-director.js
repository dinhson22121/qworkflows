(function (root) {
  'use strict';

  const pose = root.QWCompanionPose ?? require('./companion-pose.js');
  const { BASE, PRIORITY, CLIPS, REACHES } = root.QWCompanionClips ?? require('./companion-clips.js');

  const WORK_CLIPS = Object.freeze({
    running: 'typing', testing: 'typing', building: 'typing', versioning: 'typing', editing: 'typing', tool: 'typing',
    reading: 'screen', reviewing: 'screen', web: 'screen', delegating: 'screen',
    thinking: 'think',
  });
  const SMALL_STAGE_CLIPS = Object.freeze({ typing: 'screen', think: 'thinkHigh', rest: 'restHigh', bow: 'byeWave', shy: 'byeWave' });
  const CLICK_CLIPS = Object.freeze(['byeWave', 'giggle', 'surprised', 'shy']);
  const WORRIED_CLIPS = Object.freeze(['worriedClasp', 'worriedMouth']);
  const FIDGET_CLIPS = Object.freeze(['lookAround', 'stretch']);
  const GESTURE_CLIPS = Object.freeze({ nod: 'nod', wave: 'byeWave', think: 'think', type: 'typing', happy: 'giggle', worried: 'worriedClasp', stretch: 'stretch', sleep: 'dozeOff' });
  const MOOD_CLIPS = Object.freeze({ happy: 'giggle', worried: 'worriedClasp', focused: 'think', sleepy: 'yawn' });
  const BORED_AFTER_SEC = 180;
  const DOZE_AFTER_SEC = 600;
  const FIDGET_GAP_SEC = Object.freeze({ min: 30, max: 60 });
  const YAWN_GAP_SEC = Object.freeze({ min: 90, max: 240 });
  const NIGHT = Object.freeze({ from: 23, to: 5 });
  const FACE = Object.freeze({ relaxed: 0.65, happy: 0, sad: 0, surprised: 0, oh: 0, aa: 0, blink: 0 });
  const NO_GAZE = Object.freeze([0, 0]);

  const between = (gap, random) => gap.min + random() * (gap.max - gap.min);
  const pick = (names, random) => names[Math.min(names.length - 1, Math.floor(random() * names.length))];
  const isNight = (hour) => hour >= NIGHT.from || hour < NIGHT.to;
  const isQuiet = (situation) => situation === 'idle' || situation === 'finished';
  const mix = (a, b, w) => a.map((value, i) => value + (b[i] - value) * w);

  function compileKey(key) {
    const bones = {};
    for (const [name, euler] of Object.entries(BASE)) {
      bones[name] = pose.quatFromEuler(key.bones?.[name] ?? euler);
    }
    const reach = {};
    for (const [anchor, upperArm] of Object.entries(REACHES)) {
      reach[anchor] = key.bones?.rightUpperArm === upperArm ? 1 : 0;
    }
    return { at: key.at, bones, reach, face: { ...FACE, ...key.face }, gaze: key.gaze ?? NO_GAZE, root: key.root ?? NO_GAZE };
  }

  const compiled = new Map();

  function keysOf(name) {
    if (!compiled.has(name)) {
      compiled.set(name, CLIPS[name].keys.map(compileKey));
    }
    return compiled.get(name);
  }

  function blendFrames(from, to, weight) {
    if (weight >= 1) return to;
    const bones = {};
    for (const name of Object.keys(to.bones)) {
      bones[name] = pose.slerp(from.bones[name], to.bones[name], weight);
    }
    const face = {};
    for (const name of Object.keys(to.face)) {
      face[name] = from.face[name] + (to.face[name] - from.face[name]) * weight;
    }
    const reach = {};
    for (const name of Object.keys(to.reach)) {
      reach[name] = from.reach[name] + (to.reach[name] - from.reach[name]) * weight;
    }
    return { bones, reach, face, gaze: mix(from.gaze, to.gaze, weight), root: mix(from.root, to.root, weight) };
  }

  function sampleClip(name, timeSec) {
    const { loop, duration } = CLIPS[name];
    const keys = keysOf(name);
    const t = loop ? ((timeSec % duration) + duration) % duration : Math.max(timeSec, 0);
    let index = keys.length - 1;
    while (index > 0 && keys[index].at > t) index -= 1;
    const from = keys[index];
    const to = keys[index + 1] ?? (loop ? { ...keys[0], at: duration } : from);
    const span = to.at - from.at;
    return span > 0 ? blendFrames(from, to, pose.smoothStep((t - from.at) / span)) : from;
  }

  function baseName(state, nowSec) {
    const { situation, activity } = state.input;
    if (situation === 'waiting') return 'attention';
    if (situation === 'working') return WORK_CLIPS[activity] ?? 'rest';
    return nowSec - state.quietSinceSec >= DOZE_AFTER_SEC ? 'doze' : 'rest';
  }

  function stagedName(env, name) {
    return env.isCompact() ? SMALL_STAGE_CLIPS[name] ?? name : name;
  }

  function statePriority(situation) {
    if (situation === 'waiting') return PRIORITY.waiting;
    return situation === 'working' ? PRIORITY.work : PRIORITY.idle;
  }

  function request(env, state, name, nowSec) {
    const staged = stagedName(env, name);
    const floor = state.shot ? CLIPS[state.shot.name].priority : 0;
    const needed = state.input.situation === 'waiting' ? PRIORITY.finished : 0;
    if (CLIPS[staged].priority < Math.max(floor, needed)) return false;
    state.shot = { name: staged, startSec: nowSec };
    return true;
  }

  function reactToFailure(env, state, nowSec) {
    const { failedAt, situation } = state.input;
    const isNew = Number(failedAt) > state.worriedAt;
    state.worriedAt = Math.max(state.worriedAt, Number(failedAt));
    if (isNew && situation !== 'waiting') {
      request(env, state, pick(WORRIED_CLIPS, env.random), nowSec);
    }
  }

  function reactToSituation(env, state, previous, nowSec) {
    const { situation } = state.input;
    if (situation === previous.situation) return;
    const dozing = isQuiet(previous.situation) && nowSec - state.quietSinceSec >= DOZE_AFTER_SEC;
    if (state.shot && CLIPS[state.shot.name].priority < statePriority(situation)) state.shot = null;
    if (situation === 'waiting') {
      request(env, state, 'wave', nowSec);
    } else if (previous.situation === 'waiting') {
      state.shot = null;
      request(env, state, env.random() < 0.5 ? 'bow' : 'byeWave', nowSec);
    } else if (situation === 'finished' && previous.situation === 'working') {
      request(env, state, 'cheer', nowSec);
    } else if (situation === 'working') {
      request(env, state, dozing ? 'wake' : 'nod', nowSec);
    }
  }

  function trackQuiet(env, state, previous, nowSec) {
    const quiet = isQuiet(state.input.situation);
    if (quiet && !isQuiet(previous.situation)) {
      state.quietSinceSec = nowSec;
      state.fidgetAtSec = nowSec + BORED_AFTER_SEC;
    }
  }

  function startScheduled(env, state, nowSec) {
    if (state.shot) return;
    const base = baseName(state, nowSec);
    if (base === 'doze') {
      if (!state.dozedOff) request(env, state, 'dozeOff', nowSec);
      state.dozedOff = true;
      return;
    }
    state.dozedOff = false;
    if (isNight(env.hourNow()) && nowSec >= state.yawnAtSec && state.input.situation !== 'waiting') {
      state.yawnAtSec = nowSec + between(YAWN_GAP_SEC, env.random);
      request(env, state, 'yawn', nowSec);
    } else if (isQuiet(state.input.situation) && nowSec >= state.fidgetAtSec) {
      state.fidgetAtSec = nowSec + between(FIDGET_GAP_SEC, env.random);
      request(env, state, pick(FIDGET_CLIPS, env.random), nowSec);
    }
  }

  function chooseClip(env, state, nowSec) {
    if (state.shot && nowSec - state.shot.startSec >= CLIPS[state.shot.name].duration) {
      state.shot = null;
    }
    startScheduled(env, state, nowSec);
    return state.shot ?? { name: stagedName(env, baseName(state, nowSec)), startSec: 0 };
  }

  function frameAt(env, state, nowSec) {
    const chosen = chooseClip(env, state, nowSec);
    if (!state.playing || chosen.name !== state.playing.name || chosen.startSec !== state.playing.startSec) {
      state.from = state.last;
      state.playing = { ...chosen, switchSec: nowSec };
    }
    const spec = CLIPS[chosen.name];
    const weight = state.from ? pose.smoothStep((nowSec - state.playing.switchSec) / spec.blend) : 1;
    const sample = sampleClip(chosen.name, nowSec - chosen.startSec);
    state.last = weight < 1 ? blendFrames(state.from, sample, weight) : sample;
    const fps = weight < 1 ? Math.max(spec.fps, CLIPS.nod.fps) : spec.fps;
    return { ...state.last, name: chosen.name, fps, breathRate: spec.breathRate ?? 1 };
  }

  function stillFrame(env, state) {
    const name = state.input.situation === 'waiting' ? 'attention' : 'restHigh';
    const sample = sampleClip(name, 0);
    state.from = null;
    state.playing = null;
    state.shot = null;
    state.last = sample;
    return { ...sample, face: { ...sample.face, blink: 0, aa: 0, oh: 0 }, name, fps: CLIPS[name].fps, breathRate: 0 };
  }

  function createDirector({ random = Math.random, hourNow = () => new Date().getHours(), isCompact = () => false } = {}) {
    const env = { random, hourNow, isCompact };
    const state = { input: null, shot: null, playing: null, from: null, last: null, quietSinceSec: 0, fidgetAtSec: Infinity, yawnAtSec: 0, dozedOff: false, worriedAt: 0 };
    return {
      observe(input, nowSec) {
        const next = { situation: input.situation || 'idle', activity: input.activity || '', failedAt: input.failedAt || '' };
        const previous = state.input;
        state.input = next;
        if (!previous) {
          state.worriedAt = Number(next.failedAt);
          state.quietSinceSec = nowSec;
          state.fidgetAtSec = nowSec + BORED_AFTER_SEC;
          state.yawnAtSec = nowSec + between(YAWN_GAP_SEC, random);
          return;
        }
        reactToFailure(env, state, nowSec);
        reactToSituation(env, state, previous, nowSec);
        trackQuiet(env, state, previous, nowSec);
      },
      poke(nowSec) {
        if (state.input?.situation !== 'waiting') request(env, state, pick(CLICK_CLIPS, random), nowSec);
      },
      gesture(name, mood, nowSec) {
        const found = [[GESTURE_CLIPS, name], [MOOD_CLIPS, mood]].find(([clips, key]) => Object.hasOwn(clips, key));
        if (!found || !state.input) return;
        const [clips, key] = found;
        request(env, state, clips[key], nowSec);
      },
      wave(nowSec) {
        request(env, state, 'byeWave', nowSec);
      },
      frame(nowSec) {
        if (!state.input) this.observe({}, nowSec);
        return frameAt(env, state, nowSec);
      },
      still() {
        if (!state.input) this.observe({}, 0);
        return stillFrame(env, state);
      },
    };
  }

  const api = { createDirector };
  root.QWCompanionDirector = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
