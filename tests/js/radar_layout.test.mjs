import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { element, createWindow } from './radar_dom.mjs';

const require = createRequire(import.meta.url);
const model = require('../../internal/platform/web/assets/static/radar_layout_model.js');
const layout = require('../../internal/platform/web/assets/static/radar_layout.js');

const WIDE = { width: 480, height: 500 };
const CARD = { w: 136, h: 78 };
const OWNER = { cx: 240, cy: 250, r: 40 };
const KEY = 'qw_radar_layout';

function rect(id, slot, x, y, { ordinal = 0, parent } = {}) {
  return { id, slot, ordinal, parent, x, y, w: CARD.w, h: CARD.h };
}

function planWith(cards, store = model.emptyStore(), { live, canvas = WIDE, owner = OWNER } = {}) {
  const saved = model.savedMaps(store.wide, canvas, live);
  return model.placeCards({ canvas, cards, owner }, saved);
}

function store(shape) {
  return { ...model.emptyStore(), wide: shape };
}

function overlapsBox(a, b) {
  return a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
}

function near(point, x, y) {
  return Math.abs(point.x - x) < 1e-9 && Math.abs(point.y - y) < 1e-9;
}

function mutationsIn(el) {
  return [el, ...el.descendants()].reduce((sum, node) => sum + node.mutations, 0);
}

function fraction(cx, cy) {
  return [cx / WIDE.width, cy / WIDE.height];
}

test('storage starts empty when nothing is stored, when the data is broken, or when the version differs', () => {
  const broken = { getItem: () => '{nope', setItem() {} };
  const oldVersion = { getItem: () => JSON.stringify({ v: 0, wide: { ids: [] } }), setItem() {} };

  assert.deepEqual(model.readStore({ getItem: () => null }), model.emptyStore());
  assert.deepEqual(model.readStore(broken), model.emptyStore());
  assert.deepEqual(model.readStore(oldVersion), model.emptyStore());
});

test('storage keeps only valid entries and at most 200 id entries, newest kept', () => {
  const ids = Array.from({ length: 205 }, (_, i) => [`n${i}`, 0.5, 0.5, `s#${i}`]);
  const raw = { v: 1, wide: { ids: [...ids, ['bad', 2, 0.5, 'x'], ['nan', Number.NaN, 0.5, 'x'], ['inf', Infinity, 0.5, 'x']], slots: [['k#0', 0.1, 0.2], ['k#1', -1, 0]] }, narrow: 'junk' };
  const read = model.readStore({ getItem: () => JSON.stringify(raw) });

  assert.equal(read.wide.ids.length, 200);
  assert.equal(read.wide.ids[0][0], 'n5');
  assert.deepEqual(read.wide.slots, [['k#0', 0.1, 0.2]]);
  assert.deepEqual(read.narrow, { ids: [], slots: [] });
});

test('storage that is blocked reads as empty and reports the failed write', () => {
  const blocked = { getItem() { throw new Error('denied'); }, setItem() { throw new Error('denied'); } };

  assert.deepEqual(model.readStore(blocked), model.emptyStore());
  assert.equal(model.writeStore(blocked, model.emptyStore()), false);
  assert.deepEqual(model.readStore(null), model.emptyStore());
});

test('storage writes the versioned JSON and reports success', () => {
  const saved = new Map();
  const memory = { setItem: (key, value) => saved.set(key, value) };
  const next = model.rememberPlacement(model.emptyStore(), 'wide', { id: 'a', slot: 's', ordinal: 0 }, { x: 0.25, y: 0.5 });

  assert.equal(model.writeStore(memory, next), true);
  assert.deepEqual(model.parseStore(JSON.parse(saved.get(KEY))), next);
});

test('remembering a card replaces its earlier entries and keeps the other cards', () => {
  const first = model.rememberPlacement(model.emptyStore(), 'wide', { id: 'a', slot: 's', ordinal: 0 }, { x: 0.1, y: 0.1 });
  const second = model.rememberPlacement(first, 'wide', { id: 'b', slot: 't', ordinal: 0 }, { x: 0.2, y: 0.2 });
  const moved = model.rememberPlacement(second, 'wide', { id: 'a', slot: 's', ordinal: 0 }, { x: 0.9, y: 0.9 });

  assert.deepEqual(moved.wide.ids.map(([id]) => id), ['b', 'a']);
  assert.deepEqual(moved.wide.ids[1], ['a', 0.9, 0.9, 's#0']);
  assert.deepEqual(moved.wide.slots, [['t#0', 0.2, 0.2], ['s#0', 0.9, 0.9]]);
  assert.equal(first.wide.ids.length, 1);
});

test('cards without any saved place keep the server place', () => {
  const cards = [rect('a', 's', 20, 20), rect('b', 't', 300, 300)];
  const placed = planWith(cards);

  assert.deepEqual(placed.cards, cards.map(({ x, y, w, h }) => ({ x, y, w, h })));
});

test('a saved id moves the card so that its centre sits at the saved fraction', () => {
  const [fx, fy] = fraction(100, 120);
  const shape = { ids: [['a', fx, fy, 's#0']], slots: [] };
  const placed = planWith([rect('a', 's', 20, 20)], store(shape));

  assert.deepEqual(placed.cards[0], { x: 32, y: 81, w: CARD.w, h: CARD.h });
});

test('a saved place is clamped so that the whole card stays inside the canvas', () => {
  const shape = { ids: [['a', 0, 0, 's#0'], ['b', 1, 1, 't#0']], slots: [] };
  const placed = planWith([rect('a', 's', 20, 20), rect('b', 't', 20, 20)], store(shape));

  assert.deepEqual([placed.cards[0].x, placed.cards[0].y], [0, 0]);
  assert.deepEqual([placed.cards[1].x, placed.cards[1].y], [WIDE.width - CARD.w, WIDE.height - CARD.h]);
});

test('a new session takes the saved slot when no visible card uses it', () => {
  const shape = { ids: [], slots: [['lead|claude-code|proj#0', ...fraction(100, 120)]] };
  const placed = planWith([rect('new-session', 'lead|claude-code|proj', 20, 20)], store(shape));

  assert.deepEqual([placed.cards[0].x, placed.cards[0].y], [32, 81]);
});

test('a saved slot is not taken by a card when a visible card still uses it', () => {
  const [fx, fy] = fraction(100, 120);
  const shape = { ids: [['a', ...fraction(400, 440), 'lead|claude-code|proj#0']], slots: [['lead|claude-code|proj#0', fx, fy]] };
  const cards = [rect('b', 'lead|claude-code|proj', 20, 20, { ordinal: 0 }), rect('a', 'lead|claude-code|proj', 300, 300, { ordinal: 1 })];
  const placed = planWith(cards, store(shape));

  assert.deepEqual([placed.cards[0].x, placed.cards[0].y], [20, 20]);
  assert.deepEqual([placed.cards[1].x, placed.cards[1].y], [332, 401]);
});

test('two leads of the same tool and project keep separate saved slots by ordinal', () => {
  const shape = { ids: [], slots: [['lead|claude-code|p#0', ...fraction(100, 120)], ['lead|claude-code|p#1', ...fraction(380, 400)]] };
  const cards = [rect('x', 'lead|claude-code|p', 20, 20, { ordinal: 0 }), rect('y', 'lead|claude-code|p', 300, 300, { ordinal: 1 })];
  const placed = planWith(cards, store(shape));

  assert.deepEqual([placed.cards[0].x, placed.cards[0].y], [32, 81]);
  assert.deepEqual([placed.cards[1].x, placed.cards[1].y], [312, 361]);
});

test('a card without a place moves off a moved card it would overlap, with the gap', () => {
  const [fx, fy] = fraction(100, 120);
  const shape = { ids: [['moved', fx, fy, 's#0']], slots: [] };
  const cards = [rect('moved', 's', 20, 20), rect('plain', 't', 40, 60)];
  const placed = planWith(cards, store(shape));
  const moved = placed.cards[0];
  const plain = placed.cards[1];

  assert.notDeepEqual(plain, cards[1]);
  assert.equal(overlapsBox(plain, moved), false);
  const gapX = Math.max(moved.x - (plain.x + plain.w), plain.x - (moved.x + moved.w));
  const gapY = Math.max(moved.y - (plain.y + plain.h), plain.y - (moved.y + moved.h));
  assert.ok(Math.max(gapX, gapY) >= 8 - 0.001);
});

test('a card without a place moves off the owner', () => {
  const [fx, fy] = fraction(OWNER.cx, OWNER.cy);
  const shape = { ids: [['owner', fx, fy, 'owner#0']], slots: [] };
  const cards = [rect('plain', 't', OWNER.cx - 60, OWNER.cy - 30)];
  const placed = planWith(cards, store(shape));

  assert.equal(overlapsBox(placed.cards[0], { x: OWNER.cx - OWNER.r, y: OWNER.cy - OWNER.r, w: 2 * OWNER.r, h: 2 * OWNER.r }), false);
});

test('a card keeps the server place when no free place exists', () => {
  const small = { width: 150, height: 90 };
  const [fx, fy] = [68 / small.width, 39 / small.height];
  const shape = { ids: [['moved', fx, fy, 's#0']], slots: [] };
  const cards = [rect('moved', 's', 0, 0), rect('plain', 't', 0, 0)];
  const placed = planWith(cards, store(shape), { canvas: small });

  assert.deepEqual([placed.cards[1].x, placed.cards[1].y], [0, 0]);
});

test('a subagent without a saved place moves along with its lead', () => {
  const [fx, fy] = fraction(100, 120);
  const shape = { ids: [['lead', fx, fy, 'lead|c|p#0']], slots: [] };
  const cards = [rect('lead', 'lead|c|p', 20, 20), rect('sub', 'sub|lead|x', 20, 200, { parent: 'lead' })];
  const placed = planWith(cards, store(shape));

  assert.deepEqual([placed.cards[1].x, placed.cards[1].y], [32, 261]);
});

test('a subagent with its own saved place keeps it when its lead moves', () => {
  const shape = { ids: [['lead', ...fraction(100, 120), 'lead|c|p#0'], ['sub', ...fraction(400, 440), 'sub|lead|x#0']], slots: [] };
  const cards = [rect('lead', 'lead|c|p', 20, 20), rect('sub', 'sub|lead|x', 20, 200, { parent: 'lead' })];
  const placed = planWith(cards, store(shape));

  assert.deepEqual([placed.cards[1].x, placed.cards[1].y], [332, 401]);
});

test('the same input gives the same placement', () => {
  const [fx, fy] = fraction(100, 120);
  const shape = { ids: [['moved', fx, fy, 's#0']], slots: [] };
  const cards = [rect('moved', 's', 20, 20), rect('plain', 't', 40, 60), rect('other', 'u', 40, 62)];

  assert.deepEqual(planWith(cards, store(shape)), planWith(cards, store(shape)));
});

test('nearest free search prefers the closest spot', () => {
  const found = model.nearestFree({ x: 0, y: 0, w: CARD.w, h: CARD.h }, [{ x: 0, y: 0, w: CARD.w, h: CARD.h }], WIDE);

  assert.ok(found);
  assert.equal(overlapsBox(found, { x: 0, y: 0, w: CARD.w, h: CARD.h }), false);
  assert.ok(found.x + found.y > 0);
});

test('line ends stay finite when two centres are identical', () => {
  const node = { x: 100, y: 100, hw: 68, hh: 39 };
  const ends = model.lineEnds(node, node);

  assert.ok(Number.isFinite(ends.start.x) && Number.isFinite(ends.start.y));
  assert.ok(Number.isFinite(ends.end.x) && Number.isFinite(ends.end.y));
  assert.deepEqual(ends.start, { x: 100, y: 100 });
});

test('a line from the owner starts on the owner circle and ends on the card edge', () => {
  const ends = model.lineEnds({ x: 240, y: 250, r: 40 }, { x: 240, y: 100, hw: 68, hh: 39 });

  assert.ok(near(ends.start, 240, 210));
  assert.ok(near(ends.end, 240, 139));
});

test('a spark is hidden when its line is shorter than 36 units', () => {
  assert.equal(model.sparkAt({ start: { x: 0, y: 0 }, end: { x: 20, y: 0 } }).visible, false);
  assert.equal(model.sparkAt({ start: { x: 0, y: 0 }, end: { x: 40, y: 0 } }).visible, true);
});

function svgCard(card) {
  return element('foreignObject', {
    'data-radar-node': card.id,
    'data-radar-slot': card.slot,
    x: card.x,
    y: card.y,
    width: CARD.w,
    height: CARD.h,
  });
}

function buildCanvas(cards, { shape = 'wide' } = {}) {
  const owner = element('g', { 'data-radar-node': 'owner', 'data-radar-slot': 'owner', tabindex: '0' }, [
    element('circle', { class: 'radar-glow', cx: OWNER.cx, cy: OWNER.cy, r: 170 }),
    element('circle', { class: 'radar-owner', cx: OWNER.cx, cy: OWNER.cy, r: OWNER.r }),
    element('text', { class: 'radar-owner-name' }),
  ]);
  const lines = cards.map((card) => element('line', { class: 'radar-line', x1: 0, y1: 0, x2: 0, y2: 0, 'data-from': card.from ?? 'owner', 'data-to': card.id }));
  const sparks = cards.filter((card) => card.spark).map((card) => element('circle', { class: 'radar-spark', cx: 0, cy: 0, r: 3.5, 'data-from': card.from ?? 'owner', 'data-to': card.id }));
  const canvas = element('svg', { class: `radar-canvas radar-${shape} is-large`, viewBox: `0 0 ${WIDE.width} ${WIDE.height}` }, [
    owner,
    element('g', { 'aria-hidden': 'true' }, [...lines, ...sparks]),
    ...cards.map(svgCard),
  ]);
  return canvas;
}

const SERVER = [
  { id: 'lead', slot: 'lead|claude-code|p', x: 20, y: 20 },
  { id: 'sub', slot: 'sub|lead|x', x: 20, y: 200, from: 'lead' },
];

function mount(cards = SERVER, { storage, refreshServer, withReset = true } = {}) {
  const env = createWindow();
  if (storage !== undefined) env.win.storage.set(KEY, storage);
  const canvas = buildCanvas(cards);
  env.body.append(canvas);
  if (withReset) env.body.append(element('button', { 'data-radar-reset': '' }));
  const calls = { refresh: 0 };
  const refresh = refreshServer ?? (() => { calls.refresh += 1; });
  const api = layout.bind(env.win, { refreshServer: refresh });
  const node = (id) => env.body.querySelector(`[data-radar-node="${id}"]`);
  const replaceCanvas = (next) => {
    env.body.children = [];
    env.body.append(next);
  };
  return { ...env, canvas, api, calls, node, replaceCanvas, stored: () => model.parseStore(JSON.parse(env.win.storage.get(KEY))) };
}

function storedEntry(id) {
  return JSON.stringify({ v: 1, wide: { ids: [[id, ...fraction(108, 59), `lead|claude-code|p#0`]], slots: [] }, narrow: { ids: [], slots: [] } });
}

test('a stored place is applied on load and the lines follow the card', () => {
  const env = mount(SERVER, { storage: storedEntry('lead') });

  assert.equal(env.node('lead').getAttribute('x'), '40');
  assert.equal(env.node('lead').getAttribute('y'), '20');
  const line = env.canvas.querySelector('line[data-to="lead"]');
  assert.notEqual(line.getAttribute('x2'), '0');
});

test('without any stored place the picture is left untouched', () => {
  const env = mount();

  assert.equal(mutationsIn(env.canvas), 0);
  assert.equal(env.node('lead').getAttribute('x'), '20');
});

test('a broken stored value falls back to the automatic layout', () => {
  const env = mount(SERVER, { storage: '{broken' });

  assert.equal(env.node('lead').getAttribute('x'), '20');
  assert.equal(mutationsIn(env.canvas), 0);
});

test('blocked storage still lets the user move a card for this visit', () => {
  const env = createWindow();
  Object.defineProperty(env.win, 'localStorage', { get() { throw new Error('denied'); } });
  const canvas = buildCanvas(SERVER);
  env.body.append(canvas);
  layout.bind(env.win, { refreshServer() {} });
  const node = canvas.querySelector('[data-radar-node="lead"]');

  env.win.emit('keydown', { key: 'ArrowRight', altKey: true, target: node, preventDefault() {} });

  assert.equal(node.getAttribute('x'), '32');
});

test('mouse drag moves the card under the pointer, saves on release and swallows the one click after', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 103, clientY: 59 });
  env.win.runFrames();
  assert.equal(lead.getAttribute('x'), '20', 'under 5px is not a drag yet');

  env.win.emit('pointermove', { pointerId: 1, clientX: 120, clientY: 59 });
  env.win.runFrames();
  assert.equal(lead.getAttribute('x'), '40');
  assert.ok(lead.classList.contains('is-dragging'));

  env.win.emit('pointerup', { pointerId: 1, clientX: 126, clientY: 59 });
  assert.equal(env.stored().wide.ids.length, 1);
  assert.equal(lead.getAttribute('x'), '46', 'the release point counts, not the last frame');
  assert.equal(lead.classList.contains('is-dragging'), false);

  assert.equal(env.win.emit('click', { target: lead }).defaultPrevented, true);
  assert.equal(env.win.emit('click', { target: lead }).defaultPrevented, false);
});

test('a press without movement is an ordinary click and saves nothing', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointerup', { pointerId: 1 });

  assert.equal(env.win.emit('click', { target: lead }).defaultPrevented, false);
  assert.equal(env.win.storage.has(KEY), false);
});

test('a secondary button does not start a drag', () => {
  const env = mount();
  env.win.emit('pointerdown', { target: env.node('lead'), button: 2, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.runFrames();

  assert.equal(env.node('lead').getAttribute('x'), '20');
});

test('Escape restores the old place and nothing is saved', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.runFrames();
  env.win.emit('keydown', { key: 'Escape' });

  assert.equal(env.calls.refresh, 1, 'the server layout is fetched back');
  assert.equal(env.win.storage.has(KEY), false);
  env.win.emit('pointerup', { pointerId: 1, clientX: 140, clientY: 59 });
  assert.equal(env.win.emit('click', { target: lead }).defaultPrevented, true, 'letting go after Escape opens nothing');
  assert.equal(env.win.emit('click', { target: lead }).defaultPrevented, false);
});

test('pointercancel during a drag restores the old place', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.runFrames();
  env.win.emit('pointercancel', { pointerId: 1 });

  assert.equal(env.calls.refresh, 1);
  assert.equal(env.win.storage.has(KEY), false);
});

test('a live refresh in the middle of a drag keeps the card where the user holds it', () => {
  const env = mount();
  env.win.emit('pointerdown', { target: env.node('lead'), button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.runFrames();
  env.replaceCanvas(buildCanvas(SERVER));
  env.win.emit('qw:refreshed');
  env.win.emit('pointermove', { pointerId: 1, clientX: 160, clientY: 59 });
  env.win.runFrames();

  assert.equal(env.node('lead').getAttribute('x'), '80');
  env.win.emit('pointerup', { pointerId: 1, clientX: 160, clientY: 59 });
  assert.equal(env.stored().wide.ids[0][0], 'lead');
});

test('a card that disappears during a drag ends the drag without saving', () => {
  const env = mount();
  env.win.emit('pointerdown', { target: env.node('lead'), button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.runFrames();
  env.replaceCanvas(buildCanvas([SERVER[1]]));
  env.win.emit('qw:refreshed');
  env.win.emit('pointerup', { pointerId: 1 });

  assert.equal(env.win.storage.has(KEY), false);
});

test('a drag moves the owner, its group gets a transform and the lines follow', () => {
  const env = mount();
  const owner = env.canvas.querySelector('[data-radar-node="owner"]');
  env.win.emit('pointerdown', { target: owner, button: 0, pointerId: 1, pointerType: 'mouse', clientX: OWNER.cx, clientY: OWNER.cy });
  env.win.emit('pointermove', { pointerId: 1, clientX: OWNER.cx + 30, clientY: OWNER.cy });
  env.win.runFrames();

  assert.equal(owner.getAttribute('transform'), 'translate(30 0)');
  const line = env.canvas.querySelector('line[data-to="lead"]');
  assert.notEqual(line.getAttribute('x1'), '0');
  env.win.emit('pointerup', { pointerId: 1, clientX: OWNER.cx + 30, clientY: OWNER.cy });
  assert.equal(env.stored().wide.ids[0][0], 'owner');
});

test('dragging a card inside the owner does not produce NaN geometry', () => {
  const env = mount();
  env.win.emit('pointerdown', { target: env.node('sub'), button: 0, pointerId: 1, pointerType: 'mouse', clientX: 88, clientY: 239 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 240, clientY: 250 });
  env.win.runFrames();

  env.canvas.querySelectorAll('line').forEach((line) => {
    ['x1', 'y1', 'x2', 'y2'].forEach((name) => assert.ok(Number.isFinite(Number(line.getAttribute(name)))));
  });
});

test('a touch hold of 350 ms starts a drag and the browser cannot scroll or open the menu during it', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 2, pointerType: 'touch', clientX: 100, clientY: 59 });
  env.win.runTimers();
  assert.equal(env.win.emit('contextmenu', { target: lead }).defaultPrevented, true);
  env.win.emit('pointermove', { pointerId: 2, clientX: 130, clientY: 59 });
  env.win.runFrames();

  assert.equal(lead.getAttribute('x'), '50');
  assert.equal(env.win.emit('touchmove', { target: lead }).defaultPrevented, true);
  env.win.emit('pointerup', { pointerId: 2 });
  assert.equal(env.win.emit('touchmove', { target: lead }).defaultPrevented, false);
});

test('a touch that moves more than 10 px before the hold scrolls the page and starts no drag', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 2, pointerType: 'touch', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 2, clientX: 100, clientY: 80 });
  env.win.runTimers();
  env.win.emit('pointermove', { pointerId: 2, clientX: 140, clientY: 80 });
  env.win.runFrames();

  assert.equal(lead.getAttribute('x'), '20');
  assert.equal(env.win.emit('touchmove', { target: lead }).defaultPrevented, false);
  assert.equal(env.win.emit('contextmenu', { target: lead }).defaultPrevented, false);
});

test('Alt with an arrow key moves a card by 12, Alt with Shift by 48, and saves each move', () => {
  const env = mount();
  const lead = env.node('lead');
  const press = (extra) => env.win.emit('keydown', { key: 'ArrowRight', altKey: true, target: lead, preventDefault() { this.defaultPrevented = true; }, ...extra });

  const first = press({});
  assert.equal(first.defaultPrevented, true);
  assert.equal(lead.getAttribute('x'), '32');
  press({ shiftKey: true });
  assert.equal(lead.getAttribute('x'), '80');
  assert.equal(env.stored().wide.ids.length, 1);
});

test('arrow keys without Alt, or on an unrelated element, do nothing', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('keydown', { key: 'ArrowRight', altKey: false, target: lead });
  env.win.emit('keydown', { key: 'ArrowRight', altKey: true, target: { closest: () => null } });

  assert.equal(lead.getAttribute('x'), '20');
  assert.equal(env.win.storage.has(KEY), false);
});

test('reset clears every saved place, hides the button and fetches the server layout', () => {
  const env = mount(SERVER, { storage: storedEntry('lead') });
  const button = env.canvas.parentNode.children.find((child) => child.getAttribute('data-radar-reset') !== null);
  assert.equal(button.hidden, false);

  env.win.emit('click', { target: button });

  assert.deepEqual(env.stored(), model.emptyStore());
  assert.equal(button.hidden, true);
  assert.equal(env.calls.refresh, 1);
});

test('a change made in another tab is applied on the storage event', () => {
  const env = mount();
  env.win.storage.set(KEY, storedEntry('lead'));
  env.win.emitWindow('storage', { key: 'other' });
  assert.equal(env.node('lead').getAttribute('x'), '20');

  env.win.emitWindow('storage', { key: KEY });
  assert.equal(env.node('lead').getAttribute('x'), '40');
});

test('a drag starting inside the radar cannot start a native drag', () => {
  const env = mount();
  assert.equal(env.win.emit('dragstart', { target: env.node('lead') }).defaultPrevented, true);
  assert.equal(env.win.emit('dragstart', { target: element('a') }).defaultPrevented, false);
});

test('a refreshed layout keeps the reset button hidden when nothing is saved', () => {
  const env = mount();
  env.win.emit('qw:refreshed');
  const button = env.canvas.parentNode.children.find((child) => child.getAttribute('data-radar-reset') !== null);

  assert.equal(button.hidden, true);
});

test('a subagent keeps its place by id only, so another one never jumps there', () => {
  const card = { id: 'a', slot: 'sub|lead|claude_code|shop|general', ordinal: 0 };
  const store = model.rememberPlacement(model.emptyStore(), 'wide', card, { x: 0.5, y: 0.5 });
  assert.equal(store.wide.ids.length, 1);
  assert.deepEqual(store.wide.slots, []);
});

test('the owner is found again through its slot when its id entry is gone', () => {
  const saved = { ids: new Map(), slots: new Map([['owner#0', { cx: 90, cy: 80 }]]) };
  const view = { canvas: { width: 300, height: 300 }, owner: { cx: 150, cy: 150, r: 40 } };
  assert.deepEqual(model.ownerCentre(view, saved), { cx: 90, cy: 80 });
});

test('a drag without a click after it does not swallow a later click', () => {
  const env = mount();
  const lead = env.node('lead');
  env.win.emit('pointerdown', { target: lead, button: 0, pointerId: 1, pointerType: 'mouse', clientX: 100, clientY: 59 });
  env.win.emit('pointermove', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.emit('pointerup', { pointerId: 1, clientX: 140, clientY: 59 });
  env.win.runTimers();
  assert.equal(env.win.emit('click', { target: lead }).defaultPrevented, false);
});
