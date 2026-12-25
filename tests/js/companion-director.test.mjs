import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const STATIC = '../../internal/platform/web/assets/static/';
const pose = require(`${STATIC}companion-pose.js`);
const clips = require(`${STATIC}companion-clips.js`);
const directing = require(`${STATIC}companion-director.js`);

const working = (activity, failedAt = '') => ({ situation: 'working', activity, failedAt });
const WAITING = Object.freeze({ situation: 'waiting', activity: '', failedAt: '' });
const FINISHED = Object.freeze({ situation: 'finished', activity: '', failedAt: '' });
const IDLE = Object.freeze({ situation: 'idle', activity: '', failedAt: '' });

function setup({ first = IDLE, random = () => 0, hour = 12, compact = false } = {}) {
  const director = directing.createDirector({ random, hourNow: () => hour, isCompact: () => compact });
  director.observe(first, 0);
  director.frame(0);
  return director;
}

function play(director, from, to, step = 0.05) {
  const frames = [];
  for (let t = from; t <= to + 1e-9; t += step) frames.push(director.frame(t));
  return frames;
}

const after = (director, t, seconds = 1) => play(director, t, t + seconds).at(-1);
const angle = (a, b) => 2 * Math.acos(Math.min(1, Math.abs(a.reduce((sum, v, i) => sum + v * b[i], 0))));

describe('companion base motion follows the data', () => {
  test('types while commands run, reads the screen while reading, puts the hand to the chin while thinking', () => {
    for (const [activity, name] of [['running', 'typing'], ['testing', 'typing'], ['editing', 'typing'], ['reading', 'screen'], ['web', 'screen'], ['thinking', 'think'], ['replied', 'rest']]) {
      const director = setup({ first: working(activity) });
      assert.equal(after(director, 0).name, name, activity);
    }
  });

  test('skips motions with hands below the edge on a small stage', () => {
    assert.equal(after(setup({ first: working('running'), compact: true }), 0).name, 'screen');
    assert.equal(after(setup({ first: working('thinking'), compact: true }), 0).name, 'thinkHigh');
    assert.equal(after(setup({ compact: true }), 0).name, 'restHigh');
  });
});

describe('companion reactions to changes', () => {
  test('nods once when work starts and then gets to work', () => {
    const director = setup();
    director.observe(working('running'), 10);
    assert.equal(director.frame(10.1).name, 'nod');
    assert.equal(after(director, 10.1, 2).name, 'typing');
  });

  test('waves when a lead starts waiting, then holds the raised hand until answered', () => {
    const director = setup({ first: working('running') });
    director.observe(WAITING, 5);
    assert.equal(director.frame(5.1).name, 'wave');
    assert.equal(after(director, 5.1, 3).name, 'attention');
    assert.equal(after(director, 30, 60).name, 'attention');
  });

  test('thanks with a bow or a small wave when answered', () => {
    for (const [roll, name] of [[0, 'bow'], [0.9, 'byeWave']]) {
      const director = setup({ first: WAITING, random: () => roll });
      director.observe(working('running'), 8);
      assert.equal(director.frame(8.1).name, name);
    }
  });

  test('claps with a real smile when work finishes', () => {
    const director = setup({ first: working('running') });
    director.observe(FINISHED, 5);
    const frames = play(director, 5, 6.5);
    assert.equal(frames.at(-1).name, 'cheer');
    assert.ok(Math.max(...frames.map((f) => f.face.happy)) > 0.6);
  });

  test('claps once when work finishes, rests after that and can get bored', () => {
    const director = setup({ first: working('running') });
    director.observe(FINISHED, 5);
    assert.equal(after(director, 5).name, 'cheer');
    director.observe(FINISHED, 20);
    assert.notEqual(after(director, 20).name, 'cheer');
    assert.equal(after(director, 700, 8).name, 'doze');
  });

  test('does not worry again when an older failure comes back into view', () => {
    const director = setup({ first: working('running', '200') });
    director.observe(working('running', '100'), 5);
    assert.equal(after(director, 5).name, 'typing');
    director.observe(working('running', '200'), 20);
    assert.equal(after(director, 20).name, 'typing');
  });

  test('worries once for each new failure and ignores one that was already there', () => {
    const director = setup({ first: working('running', '100') });
    assert.equal(after(director, 0).name, 'typing');
    director.observe(working('running', '200'), 5);
    const worried = after(director, 5);
    assert.match(worried.name, /^worried/);
    assert.ok(worried.face.sad > 0.3);
    director.observe(working('running', '200'), 20);
    assert.equal(after(director, 20).name, 'typing');
  });

  test('lets waiting beat a failure, and a failure beat finishing', () => {
    const waiting = setup({ first: WAITING });
    waiting.observe({ ...WAITING, failedAt: '1' }, 2);
    assert.equal(after(waiting, 2).name, 'attention');
    const finished = setup({ first: working('running') });
    finished.observe({ ...FINISHED, failedAt: '1' }, 2);
    assert.match(after(finished, 2).name, /^worried/);
  });
});

describe('companion when nothing runs', () => {
  test('looks around or stretches after three minutes and dozes after ten', () => {
    const director = setup();
    assert.equal(after(director, 100).name, 'rest');
    assert.match(director.frame(181).name, /lookAround|stretch/);
    const dozing = after(director, 600, 8);
    assert.equal(dozing.name, 'doze');
    assert.equal(dozing.face.blink, 1);
  });

  test('wakes with a blink when work starts', () => {
    const director = setup();
    after(director, 600, 8);
    director.observe(working('running'), 700);
    assert.equal(director.frame(700.2).name, 'wake');
    const frames = play(director, 700.2, 704);
    assert.equal(frames.at(-1).name, 'typing');
    assert.ok(Math.min(...frames.map((f) => f.face.blink)) < 0.1);
  });

  test('yawns only between 23 and 5 o\'clock', () => {
    for (const [hour, expected] of [[23, true], [2, true], [5, false], [14, false]]) {
      const director = setup({ first: working('reading'), hour });
      const names = new Set(play(director, 0, 300, 0.5).map((f) => f.name));
      assert.equal(names.has('yawn'), expected, String(hour));
    }
  });
});

describe('companion click reactions', () => {
  test('picks one of four by chance', () => {
    const names = [0, 0.3, 0.55, 0.9].map((roll) => {
      const director = setup({ random: () => roll });
      director.poke(10);
      return director.frame(10.1).name;
    });
    assert.equal(new Set(names).size, 4);
  });

  test('keeps the raised hand when clicked while a lead waits', () => {
    const director = setup({ first: WAITING });
    director.poke(10);
    assert.equal(after(director, 10).name, 'attention');
  });
});

describe('companion blending', () => {
  test('never jumps: no joint turns more than a small step between two frames', () => {
    const director = setup();
    const script = [[1, working('running')], [4, WAITING], [8, working('thinking')], [12, working('thinking', '5')], [18, FINISHED], [24, IDLE]];
    let previous = director.frame(0);
    for (let t = 0.033; t < 30; t += 0.033) {
      while (script.length && script[0][0] <= t) director.observe(script.shift()[1], t);
      const frame = director.frame(t);
      for (const [bone, q] of Object.entries(frame.bones)) {
        assert.ok(angle(q, previous.bones[bone]) < 0.45, `${bone} at ${t.toFixed(2)} (${frame.name})`);
      }
      previous = frame;
    }
  });

  test('blends in between a quarter and half a second', () => {
    for (const [name, clip] of Object.entries(clips.CLIPS)) {
      assert.ok(clip.blend >= 0.25 && clip.blend <= 0.5, name);
    }
  });

  test('runs at 12 fps at rest, 20 for small motion and 30 for large', () => {
    assert.equal(after(setup(), 0).fps, 12);
    assert.equal(after(setup({ first: working('running') }), 0).fps, 20);
    const director = setup({ first: working('running') });
    director.observe(FINISHED, 1);
    assert.equal(director.frame(2).fps, 30);
  });
});

describe('companion still picture', () => {
  test('has open eyes and a closed mouth, also while dozing', () => {
    const director = setup();
    after(director, 600, 8);
    const still = director.still();
    assert.equal(still.face.blink, 0);
    assert.equal(still.face.aa + still.face.oh, 0);
  });

  test('keeps the hand raised while a lead waits', () => {
    const still = setup({ first: WAITING }).still();
    assert.equal(still.name, 'attention');
  });

  test('every clip only poses bones the rest pose also drives', () => {
    for (const [name, clip] of Object.entries(clips.CLIPS)) {
      for (const key of clip.keys) {
        for (const bone of Object.keys(key.bones ?? {})) assert.ok(bone in clips.BASE, `${name} ${bone}`);
      }
    }
    assert.ok(Object.keys(pose.REST).every((bone) => bone in clips.BASE));
  });
});

describe('quaternion blending', () => {
  test('turns euler angles into unit quaternions and takes the short way between them', () => {
    const a = pose.quatFromEuler([0, 0, 0]);
    const b = pose.quatFromEuler([0, 0, Math.PI / 2]);
    assert.deepEqual(a, [0, 0, 0, 1]);
    assert.ok(angle(pose.slerp(a, b, 0.5), pose.quatFromEuler([0, 0, Math.PI / 4])) < 1e-6);
    assert.ok(angle(pose.slerp(a, b.map((v) => -v), 0.5), pose.quatFromEuler([0, 0, Math.PI / 4])) < 1e-6);
    assert.ok(Math.abs(Math.hypot(...pose.slerp(a, b, 0.3)) - 1) < 1e-9);
  });
});

describe('gestures the companion chooses herself', () => {
  const play = (gesture, mood) => {
    const director = directing.createDirector({ random: () => 0, hourNow: () => 12 });
    director.observe({ situation: 'idle' }, 0);
    director.gesture(gesture, mood, 1);
    return director.frame(1.1).name;
  };

  test('drive the existing motions', () => {
    assert.deepEqual(['nod', 'wave', 'think', 'type', 'happy', 'worried', 'stretch', 'sleep'].map((g) => play(g)),
      ['nod', 'byeWave', 'think', 'typing', 'giggle', 'worriedClasp', 'stretch', 'dozeOff']);
    assert.equal(play('idle', 'sleepy'), 'yawn');
  });

  test('ignore values they do not know', () => {
    assert.deepEqual([play('__proto__', 'constructor'), play('dance', ''), play(undefined, undefined)], ['rest', 'rest', 'rest']);
  });
});
