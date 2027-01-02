import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { element, createWindow } from './radar_dom.mjs';

const require = createRequire(import.meta.url);
const model3d = require('../../internal/platform/web/assets/static/radar_3d_model.js');
const radar3d = require('../../internal/platform/web/assets/static/radar_3d.js');

function enhanceDoc(doc) {
  doc.documentElement = element('html');
  doc.activeElement = doc.body;
  doc.createElement = (tag) => element(tag);
  doc.createElementNS = (_ns, tag) => element(tag);
  const proto = Object.getPrototypeOf(doc);
  if (!proto.contains) {
    proto.contains = function contains(other) {
      for (let node = other; node; node = node.parentNode) {
        if (node === this) return true;
      }
      return false;
    };
  }
  if (!proto.insertBefore) {
    proto.insertBefore = function insertBefore(node, ref) {
      const existing = this.children.indexOf(node);
      if (existing !== -1) this.children.splice(existing, 1);
      node.parentNode = this;
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx === -1) this.children.push(node);
      else this.children.splice(idx, 0, node);
      return node;
    };
  }
  if (!proto.removeChild) {
    proto.removeChild = function removeChild(node) {
      const idx = this.children.indexOf(node);
      if (idx !== -1) this.children.splice(idx, 1);
      node.parentNode = null;
      return node;
    };
  }
  if (!proto.matches) {
    proto.matches = function matches(selector) {
      return this.closest(selector) === this;
    };
  }
}

function buildRadarSvg() {
  const rings = [72, 130, 190, 250].map((r) => element('circle', { class: 'radar-ring', cx: 240, cy: 250, r }));
  const spokes = [
    element('line', { class: 'radar-spoke', x1: 280, y1: 250, x2: 490, y2: 250 }),
    element('line', { class: 'radar-spoke', x1: 240, y1: 290, x2: 240, y2: 500 }),
  ];
  const owner = element('g', { class: 'radar-owner-node', 'data-radar-node': 'owner', 'data-radar-slot': 'owner' }, [
    element('circle', { class: 'radar-owner', cx: 240, cy: 250, r: 40 }),
  ]);
  const lines = element('g', {}, [
    element('line', { class: 'radar-line', x1: 240, y1: 210, x2: 240, y2: 104, 'data-from': 'owner', 'data-to': 'lead-1' }),
    element('line', { class: 'radar-line', x1: 240, y1: 104, x2: 240, y2: 396, 'data-from': 'lead-1', 'data-to': 'sub-1' }),
    element('circle', { class: 'radar-spark', cx: 240, cy: 150, r: 3.5, 'data-from': 'owner', 'data-to': 'lead-1' }),
  ]);
  const card1 = element('foreignObject', { id: 'c1', 'data-radar-node': 'lead-1', 'data-radar-slot': 'lead|c|p', x: 126, y: 0, width: 228, height: 104 }, [
    element('a', { class: 'radar-card', href: '/workspace?agent=lead-1' }),
  ]);
  const card2 = element('foreignObject', { id: 'c2', 'data-radar-node': 'sub-1', 'data-radar-slot': 'sub|lead|c|p|g', x: 126, y: 396, width: 228, height: 104 }, [
    element('a', { class: 'radar-card', href: '/workspace?agent=sub-1' }),
  ]);
  return element('svg', {
    class: 'radar-canvas radar-wide',
    viewBox: '0 0 480 500',
    'aria-label': 'flat label',
    'data-label-3d': '3D label',
    'data-hint-3d': '3D hint',
  }, [element('g', {}, [...rings, ...spokes]), owner, lines, card1, card2]);
}

function setup(view = '3d', { blockedStorage = false, reducedMotion = false, clock = null } = {}) {
  const { win, doc, body } = createWindow();
  enhanceDoc(doc);
  if (blockedStorage) {
    Object.defineProperty(win, 'localStorage', {
      get() { throw new Error('blocked'); },
    });
  }
  if (reducedMotion) {
    win.matchMedia = (query) => ({ matches: query === '(prefers-reduced-motion: reduce)' });
  }
  if (clock) {
    win.performance = { now: () => clock.now };
  }
  const reset = element('button', { 'data-radar-reset': '' });
  reset.hidden = true;
  const svg = buildRadarSvg();
  body.append(reset, svg);
  doc.documentElement.setAttribute('data-graph-view', view);
  const ctrl = radar3d.bind(win);
  return { win, doc, body, svg, reset, ctrl };
}

function stepFrame(win, ts) {
  while (win.frames.length) {
    const fn = win.frames.shift();
    if (fn) {
      fn(ts);
      return true;
    }
  }
  return false;
}

describe('radar 3D binding', () => {
  test('applies 3D transforms, backdrop, and a11y attributes and restores flat mode cleanly', () => {
    const { doc, svg } = setup('3d');
    assert.equal(svg.getAttribute('tabindex'), '0');
    assert.equal(svg.getAttribute('aria-label'), '3D label');
    assert.equal(svg.getAttribute('aria-describedby'), 'radar-3d-hint');
    assert.ok(svg.querySelector('.radar-3d-layer'));
    assert.ok(svg.querySelectorAll('.radar-3d-stem').length === 2);
    const cards = svg.querySelectorAll('[data-radar-node]').filter((c) => c.getAttribute('data-radar-node') !== 'owner');
    assert.ok(cards.every((c) => c.getAttribute('transform')?.includes('scale(')));

    const flatSetup = setup('3d');
    flatSetup.doc.documentElement.setAttribute('data-graph-view', 'radar');
    flatSetup.win.emit('qw:graphview');
    assert.equal(flatSetup.svg.getAttribute('viewBox'), '0 0 480 500');
    assert.equal(flatSetup.svg.getAttribute('tabindex'), null);
    assert.equal(flatSetup.svg.getAttribute('aria-label'), 'flat label');
    assert.equal(flatSetup.svg.querySelector('.radar-3d-layer'), null);
    const flatCards = flatSetup.svg.querySelectorAll('[data-radar-node]').filter((c) => c.getAttribute('data-radar-node') !== 'owner');
    assert.ok(flatCards.every((c) => c.getAttribute('transform') === null));
  });

  test('drag turns yaw and tilt, suppresses click on a card, and reset restores default angle', () => {
    const { win, svg, reset, ctrl } = setup('3d');
    const cardLink = svg.querySelector('a.radar-card');
    win.emit('pointerdown', { target: svg, button: 0, pointerId: 1, clientX: 100, clientY: 100 });
    win.emit('pointermove', { target: svg, pointerId: 1, clientX: 160, clientY: 140 });
    win.runFrames();
    assert.ok(svg.classList.contains('is-rotating'));
    win.emit('pointerup', { target: cardLink, pointerId: 1, clientX: 160, clientY: 140 });
    assert.ok(!svg.classList.contains('is-rotating'));
    assert.notDeepEqual(ctrl.getAngle(), model3d.defaultAngle());
    assert.equal(reset.hidden, false);

    const click = win.emit('click', { target: cardLink });
    assert.equal(click.defaultPrevented, true);

    win.runTimers();
    const normalClick = win.emit('click', { target: cardLink });
    assert.equal(normalClick.defaultPrevented, false);

    win.emit('click', { target: reset });
    assert.deepEqual(ctrl.getAngle(), model3d.defaultAngle());
    assert.equal(reset.hidden, true);
  });

  test('keyboard arrow keys rotate within tilt limits and Home resets', () => {
    const { win, svg, ctrl } = setup('3d');
    const start = ctrl.getAngle();
    const right = win.emit('keydown', { target: svg, key: 'ArrowRight' });
    assert.equal(right.defaultPrevented, true);
    assert.ok(ctrl.getAngle().yaw > start.yaw);
    for (let i = 0; i < 20; i += 1) win.emit('keydown', { target: svg, key: 'ArrowDown' });
    assert.equal(ctrl.getAngle().tilt, model3d.MAX_TILT);
    for (let i = 0; i < 20; i += 1) win.emit('keydown', { target: svg, key: 'ArrowUp' });
    assert.equal(ctrl.getAngle().tilt, model3d.MIN_TILT);
    win.emit('keydown', { target: svg, key: 'Home' });
    assert.deepEqual(ctrl.getAngle(), model3d.defaultAngle());
  });

  test('never moves a focused card in the DOM when depth order flips', () => {
    const { win, doc, svg } = setup('3d');
    const card = svg.querySelector('[data-radar-node="lead-1"]');
    const link = card.querySelector('a.radar-card');
    doc.activeElement = link;
    let movedFocused = false;
    const origInsert = svg.insertBefore.bind(svg);
    const origAppend = svg.append.bind(svg);
    svg.insertBefore = (node, ref) => {
      if (node === card) movedFocused = true;
      return origInsert(node, ref);
    };
    svg.append = (...nodes) => {
      if (nodes.includes(card)) movedFocused = true;
      return origAppend(...nodes);
    };
    for (let i = 0; i < 16; i += 1) win.emit('keydown', { target: svg, key: 'ArrowRight' });
    assert.equal(movedFocused, false);
  });

  test('preserves angle, ongoing drag, and canvas focus across qw:refreshed', () => {
    const { win, doc, svg, ctrl } = setup('3d');
    let refocused = false;
    svg.focus = () => {
      refocused = true;
      doc.activeElement = svg;
    };
    win.emit('focusin', { target: svg });
    win.emit('pointerdown', { target: svg, button: 0, pointerId: 7, clientX: 50, clientY: 50 });
    win.emit('pointermove', { target: svg, pointerId: 7, clientX: 90, clientY: 70 });
    win.runFrames();
    const before = ctrl.getAngle();
    doc.activeElement = doc.body;
    svg.removeAttribute('tabindex');
    win.emit('qw:refreshed');
    assert.equal(refocused, true);
    assert.equal(svg.getAttribute('tabindex'), '0');
    assert.deepEqual(ctrl.getAngle(), before);
    win.emit('pointermove', { target: svg, pointerId: 7, clientX: 120, clientY: 80 });
    win.runFrames();
    assert.ok(ctrl.getAngle().yaw > before.yaw);
  });

  test('works when localStorage throws', () => {
    const { win, svg, ctrl } = setup('3d', { blockedStorage: true });
    win.emit('keydown', { target: svg, key: 'ArrowLeft' });
    assert.ok(ctrl.getAngle().yaw < model3d.DEFAULT_YAW);
  });

  test('uses dragged flat positions from qw_radar_layout in 3D projection', () => {
    const { win, svg, ctrl } = setup('3d');
    const card = svg.querySelector('[data-radar-node="lead-1"]');
    const before = card.getAttribute('transform');
    win.localStorage.setItem('qw_radar_layout', JSON.stringify({
      v: 1,
      wide: { ids: [['lead-1', 0.85, 0.8, 'lead|c|p#0']], slots: [['lead|c|p#0', 0.85, 0.8]] },
      narrow: { ids: [], slots: [] },
    }));
    ctrl.apply();
    assert.notEqual(card.getAttribute('transform'), before);
  });

  test('omits stems and shadows for cards hidden by filter', () => {
    const { svg, ctrl } = setup('3d');
    assert.equal(svg.querySelectorAll('.radar-3d-stem').length, 2);
    assert.equal(svg.querySelectorAll('.radar-3d-shadow').length, 2);
    svg.querySelector('[data-radar-node="sub-1"]').querySelector('a.radar-card').classList.add('is-hidden');
    ctrl.apply();
    assert.equal(svg.querySelectorAll('.radar-3d-stem').length, 1);
    assert.equal(svg.querySelectorAll('.radar-3d-shadow').length, 1);
  });

  test('starting a drag blends smoothly out of blend 1 and reaches 0 across frames', () => {
    const clock = { now: 100 };
    const { win, svg, ctrl } = setup('3d', { clock });
    assert.equal(ctrl.getBlend(), 1);
    win.emit('pointerdown', { target: svg, button: 0, pointerId: 3, clientX: 100, clientY: 100 });
    win.emit('pointermove', { target: svg, pointerId: 3, clientX: 120, clientY: 105 });
    clock.now += 16;
    assert.equal(stepFrame(win, clock.now), true);
    const first = ctrl.getBlend();
    assert.ok(first > 0 && first < 1, `expected 0 < blend < 1 on first drag frame, got ${first}`);
    for (let i = 1; i <= 10; i += 1) {
      win.emit('pointermove', { target: svg, pointerId: 3, clientX: 120 + i * 5, clientY: 105 });
      clock.now += 16;
      stepFrame(win, clock.now);
    }
    assert.equal(ctrl.getBlend(), 0);
  });

  test('eases blend back to 1 over frames after drag release', () => {
    const clock = { now: 0 };
    const { win, svg, ctrl } = setup('3d', { clock });
    win.emit('pointerdown', { target: svg, button: 0, pointerId: 4, clientX: 100, clientY: 100 });
    for (let i = 1; i <= 10; i += 1) {
      win.emit('pointermove', { target: svg, pointerId: 4, clientX: 100 + i * 10, clientY: 100 + i * 2 });
      clock.now += 16;
      stepFrame(win, clock.now);
    }
    assert.equal(ctrl.getBlend(), 0);
    win.emit('pointerup', { target: svg, pointerId: 4, clientX: 200, clientY: 120 });
    assert.equal(ctrl.getBlend(), 0);

    clock.now += 60;
    assert.equal(stepFrame(win, clock.now), true);
    const mid1 = ctrl.getBlend();
    assert.ok(mid1 > 0 && mid1 < 1, `expected intermediate blend, got ${mid1}`);

    clock.now += 60;
    assert.equal(stepFrame(win, clock.now), true);
    const mid2 = ctrl.getBlend();
    assert.ok(mid2 > mid1 && mid2 < 1, `expected increasing blend, got ${mid2} after ${mid1}`);

    clock.now += 100;
    assert.equal(stepFrame(win, clock.now), true);
    assert.equal(ctrl.getBlend(), 1);
    assert.equal(stepFrame(win, clock.now + 16), false);
  });

  test('reduced motion settles blend to 1 immediately on drag release without easing frames', () => {
    const clock = { now: 0 };
    const { win, svg, ctrl } = setup('3d', { reducedMotion: true, clock });
    win.emit('pointerdown', { target: svg, button: 0, pointerId: 5, clientX: 100, clientY: 100 });
    for (let i = 1; i <= 8; i += 1) {
      win.emit('pointermove', { target: svg, pointerId: 5, clientX: 100 + i * 10, clientY: 100 });
      clock.now += 16;
      stepFrame(win, clock.now);
    }
    assert.ok(ctrl.getBlend() < 1);
    win.emit('pointerup', { target: svg, pointerId: 5, clientX: 180, clientY: 100 });
    assert.equal(ctrl.getBlend(), 1);
    assert.equal(stepFrame(win, clock.now + 16), false);
  });

  test('preserves focused card, normal clicks, and qw:refreshed during active easing', () => {
    const clock = { now: 0 };
    const { win, doc, svg, ctrl } = setup('3d', { clock });
    const card = svg.querySelector('[data-radar-node="lead-1"]');
    const link = card.querySelector('a.radar-card');
    win.emit('pointerdown', { target: svg, button: 0, pointerId: 6, clientX: 100, clientY: 100 });
    for (let i = 1; i <= 8; i += 1) {
      win.emit('pointermove', { target: svg, pointerId: 6, clientX: 100 + i * 10, clientY: 100 });
      clock.now += 16;
      stepFrame(win, clock.now);
    }
    win.emit('pointerup', { target: svg, pointerId: 6, clientX: 180, clientY: 100 });
    win.runTimers();

    doc.activeElement = link;
    let movedFocused = false;
    const origInsert = svg.insertBefore.bind(svg);
    const origAppend = svg.append.bind(svg);
    svg.insertBefore = (node, ref) => {
      if (node === card) movedFocused = true;
      return origInsert(node, ref);
    };
    svg.append = (...nodes) => {
      if (nodes.includes(card)) movedFocused = true;
      return origAppend(...nodes);
    };

    clock.now += 50;
    assert.equal(stepFrame(win, clock.now), true);
    assert.ok(ctrl.getBlend() > 0 && ctrl.getBlend() < 1);
    assert.equal(movedFocused, false);
    assert.equal(doc.activeElement, link);

    const click = win.emit('click', { target: link });
    assert.equal(click.defaultPrevented, false);

    win.emit('qw:refreshed');
    assert.equal(doc.activeElement, link);

    clock.now += 200;
    assert.equal(stepFrame(win, clock.now), true);
    assert.equal(ctrl.getBlend(), 1);
    assert.equal(movedFocused, false);
  });
});
