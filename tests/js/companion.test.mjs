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

  test('parseLabels parses valid JSON and returns null on bad input', () => {
    assert.deepEqual(companion.parseLabels('{"stage":"3D"}'), { stage: '3D' });
    assert.equal(companion.parseLabels('not-json'), null);
    assert.equal(companion.parseLabels(null), null);
  });
});

describe('companion mountCard and bindAll', () => {
  test('mounts 3D viewer, toggles fallback art, and observes bubble/situation changes', () => {
    let mountedOpts = null;
    const states = [];
    const talking = [];
    const docListeners = [];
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
    const ctrl = {
      setState(state) { states.push(state); },
      setTalking(v) { talking.push(v); },
      dispose() {},
    };
    const env = {
      document: {
        querySelectorAll: () => [card],
        addEventListener: (type, fn) => docListeners.push({ type, fn }),
      },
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
    docListeners.find((listener) => listener.type === 'qw:refreshed').fn();
    assert.deepEqual(states.at(-1), { situation: 'waiting', activity: '', failedAt: '' });
    assert.equal(talking[0], true);
  });
});

function card(dataset = { situation: 'working', activity: 'testing', failedAt: '' }) {
  const figure = {
    classList: fakeClassList(),
    dataset: { modelUrl: '/m.vrm', labels: JSON.stringify({ zoomIn: 'In', zoomOut: 'Out', reset: 'R', play: 'P', pause: 'Pa', stage: '3D' }) },
  };
  const parts = {
    '[data-companion-stage]': { classList: fakeClassList() },
    '[data-companion-figure]': figure,
    '[data-companion-subtitle]': { querySelector: () => ({ dataset }) },
    '[data-companion-bubble]': { textContent: 'x' },
  };
  return { figure, element: { querySelector: (selector) => parts[selector] ?? null } };
}

function fakeViewer() {
  const mounts = [];
  const states = [];
  return {
    mounts,
    states,
    mountCompanion(_el, options) {
      mounts.push(options);
      const controller = { setState: (state) => states.push(state), setTalking() {}, dispose() {} };
      options.onReady(controller);
      return controller;
    },
  };
}

describe('companion data for the motions', () => {
  test('hands the situation, the kind of work and the last failure to the viewer at mount', () => {
    const viewer = fakeViewer();
    const { element } = card({ situation: 'working', activity: 'testing', failed: '42' });
    companion.mountCard({ QWCompanion3D: viewer }, element);
    assert.deepEqual(viewer.states, [{ situation: 'working', activity: 'testing', failedAt: '42' }]);
  });
});

describe('companion storage guard', () => {
  test('keeps working when reading or writing storage throws', () => {
    const viewer = fakeViewer();
    const { element } = card();
    const env = { QWCompanion3D: viewer, get localStorage() { throw new Error('denied'); } };
    assert.doesNotThrow(() => companion.mountCard(env, element));
    assert.doesNotThrow(() => viewer.mounts[0].onPausedChange(true));
    const full = companion.safeStorage(() => ({ getItem() { throw new Error('denied'); }, setItem() { throw new Error('full'); } }));
    assert.equal(full.getItem('k'), null);
    assert.doesNotThrow(() => full.setItem('k', 'v'));
  });
});

describe('companion lost graphics context', () => {
  test('brings the picture back and mounts again at most once', () => {
    const viewer = fakeViewer();
    const { element, figure } = card();
    companion.mountCard({ QWCompanion3D: viewer }, element);

    viewer.mounts[0].onContextLost();
    assert.equal(figure.classList.classes.has('is-mounted'), false);
    viewer.mounts[0].onContextRestored();
    assert.equal(viewer.mounts.length, 2);
    assert.equal(figure.classList.classes.has('is-mounted'), true);

    viewer.mounts[1].onContextLost();
    viewer.mounts[1].onContextRestored();
    assert.equal(viewer.mounts.length, 2);
    assert.equal(figure.classList.classes.has('is-mounted'), false);
  });
});

describe('companion reaction to a sent message', () => {
  test('waves', () => {
    let waves = 0;
    const listeners = {};
    const node = () => ({ classList: { toggle() {}, add() {}, remove() {} }, dataset: { labels: '{}' }, addEventListener() {}, setAttribute() {}, querySelector: () => null });
    const stage = node();
    const figure = node();
    const card = {
      addEventListener: (type, fn) => { listeners[type] = fn; },
      querySelector: (selector) => ({ '[data-companion-stage]': stage, '[data-companion-figure]': figure })[selector] ?? null,
    };
    const env = { QWCompanion3D: { mountCompanion: () => ({ wave: () => { waves += 1; }, setState() {}, dispose() {} }) } };
    companion.mountCard(env, card);

    listeners['qw:message-sent']();

    assert.equal(waves, 1);
  });
});

describe('companion follows the talk', () => {
  test('passes gestures and talking on to the figure', () => {
    const calls = [];
    const listeners = {};
    const node = () => ({ classList: { toggle() {}, add() {}, remove() {} }, dataset: { labels: '{}' }, addEventListener() {}, setAttribute() {}, querySelector: () => null });
    const stage = node();
    const figure = node();
    const card = {
      addEventListener: (type, fn) => { listeners[type] = fn; },
      querySelector: (selector) => ({ '[data-companion-stage]': stage, '[data-companion-figure]': figure })[selector] ?? null,
    };
    const controller = { gesture: (...args) => calls.push(args), setTalking: (on) => calls.push(on), setState() {}, dispose() {} };
    companion.mountCard({ QWCompanion3D: { mountCompanion: () => controller } }, card);

    listeners['qw:companion-gesture']({ detail: { gesture: 'nod', mood: 'happy' } });
    listeners['qw:companion-talk']({ detail: true });

    assert.deepEqual(calls, [['nod', 'happy'], true]);
  });
});

describe('companion with her own character', () => {
  const labels = JSON.stringify({ zoomIn: 'In', zoomOut: 'Out', reset: 'Reset', play: 'Play', pause: 'Pause', stage: '3D' });

  function ownCard(fallbackUrl) {
    const credit = { hidden: false };
    const figure = {
      classList: fakeClassList(),
      dataset: { modelUrl: '/companion/character.vrm?v=1', labels, ...(fallbackUrl ? { fallbackUrl } : {}) },
    };
    const parts = {
      '[data-companion-stage]': { classList: fakeClassList() },
      '[data-companion-figure]': figure,
      '[data-companion-credit]': credit,
    };
    const mounts = [];
    const env = {
      QWCompanion3D: {
        mountCompanion(_, options) {
          mounts.push(options);
          return { setState() {}, dispose() {}, setTalking() {} };
        },
      },
    };
    companion.mountCard(env, { querySelector: (selector) => parts[selector] ?? null });
    return { credit, figure, mounts };
  }

  test('a failed load falls back to the bundled character, then to the picture', () => {
    const { credit, figure, mounts } = ownCard('/static/models/companion.vrm');

    mounts[0].onError(new Error('broken'));

    assert.equal(mounts[1].modelUrl, '/static/models/companion.vrm');
    assert.equal(credit.hidden, true);
    mounts[1].onError(new Error('broken too'));
    assert.equal(mounts.length, 2);
    assert.equal(figure.classList.classes.has('is-mounted'), false);
  });

  test('her own character keeps to the calm poses, the bundled one does not', () => {
    const { mounts } = ownCard('/static/models/companion.vrm');

    mounts[0].onError(new Error('broken'));

    assert.deepEqual(mounts.map((options) => options.calm), [true, false]);
  });

  test('a lost context switches to the bundled character once', () => {
    const { credit, mounts } = ownCard('/static/models/companion.vrm');
    mounts[0].onReady({ setState() {}, dispose() {} });

    mounts[0].onContextLost();
    mounts[0].onContextRestored();

    assert.equal(mounts.length, 2);
    assert.equal(mounts[1].modelUrl, '/static/models/companion.vrm');
    assert.equal(credit.hidden, true);
  });

  test('the bundled character alone keeps the picture on a failure', () => {
    const { mounts } = ownCard('');

    mounts[0].onError(new Error('broken'));

    assert.equal(mounts.length, 1);
  });
});
