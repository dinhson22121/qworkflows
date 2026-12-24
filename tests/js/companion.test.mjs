import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const companion = require('../../internal/platform/web/assets/static/companion.js');

function fakeClassList() {
  const classes = new Set();
  return {
    classes,
    add(name) { classes.add(name); },
    remove(name) { classes.delete(name); },
    toggle(name, force) {
      const on = force ?? !classes.has(name);
      if (on) classes.add(name);
      else classes.delete(name);
    },
  };
}

describe('companion shared helpers', () => {
  test('nextPaused respects stored preference before reduced motion', () => {
    assert.equal(companion.nextPaused('1', false), true);
    assert.equal(companion.nextPaused('0', true), false);
    assert.equal(companion.nextPaused(null, true), true);
    assert.equal(companion.nextPaused(null, false), false);
  });

  test('nextWave triggers on transition to waiting or finished only', () => {
    assert.equal(companion.nextWave('working', 'waiting'), true);
    assert.equal(companion.nextWave('working', 'finished'), true);
    assert.equal(companion.nextWave('waiting', 'waiting'), false);
    assert.equal(companion.nextWave('idle', 'working'), false);
  });

  test('parseLabels parses valid JSON and returns null on bad input', () => {
    assert.deepEqual(companion.parseLabels('{"stage":"3D"}'), { stage: '3D' });
    assert.equal(companion.parseLabels('not-json'), null);
    assert.equal(companion.parseLabels(null), null);
  });
});

describe('companion mountCard and bindAll', () => {
  test('mounts 3D viewer, toggles fallback art, and observes bubble/situation changes', () => {
    let mountedOpts = null;
    let waved = 0;
    const talking = [];
    const observers = [];
    const stage = { classList: fakeClassList() };
    const figure = {
      classList: fakeClassList(),
      dataset: {
        modelUrl: '/static/models/companion.vrm',
        labels: JSON.stringify({ zoomIn: 'In', zoomOut: 'Out', reset: 'Reset', play: 'Play', pause: 'Pause', stage: '3D' }),
      },
    };
    const toggle = {
      hidden: false,
      attrs: {},
      dataset: { labelPlay: 'Play', labelPause: 'Pause' },
      setAttribute(k, v) { this.attrs[k] = v; },
      addEventListener() {},
    };
    const sitEl = { dataset: { situation: 'working' } };
    const subtitle = { querySelector: () => sitEl };
    const bubble = { textContent: 'Working...' };
    const card = {
      querySelector(sel) {
        if (sel === '[data-companion-stage]') return stage;
        if (sel === '[data-companion-figure]') return figure;
        if (sel === '[data-companion-toggle]') return toggle;
        if (sel === '[data-companion-subtitle]') return subtitle;
        if (sel === '[data-companion-bubble]') return bubble;
        return null;
      },
    };
    class FakeObserver {
      constructor(cb) { this.cb = cb; observers.push(this); }
      observe() {}
    }
    const ctrl = {
      wave() { waved += 1; },
      setTalking(v) { talking.push(v); },
      dispose() {},
    };
    const env = {
      document: { querySelectorAll: () => [card] },
      MutationObserver: FakeObserver,
      QWCompanion3D: {
        mountCompanion(el, opts) {
          assert.equal(el, figure);
          mountedOpts = opts;
          opts.onReady(ctrl);
          return ctrl;
        },
      },
    };

    const bound = companion.bindAll(env);
    assert.equal(bound.length, 1);
    assert.equal(mountedOpts.modelUrl, '/static/models/companion.vrm');
    assert.equal(figure.classList.classes.has('is-mounted'), true);
    assert.equal(toggle.hidden, true);

    sitEl.dataset.situation = 'waiting';
    bubble.textContent = 'Need approval';
    observers[0].cb();
    assert.equal(waved, 1);
    assert.equal(talking[0], true);
  });
});
