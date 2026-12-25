import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const enlarge = require('../../internal/platform/web/assets/static/enlarge.js');

function setup({ side = { width: 220, right: 220, bottom: 900 }, overlay = null } = {}) {
  const listeners = {};
  const focused = [];
  const style = new Map();
  const scrolls = [];
  const body = {
    dataset: {},
    style: { setProperty: (name, value) => style.set(name, value) },
  };
  const card = (name) => {
    const list = { scrollTop: 0, scrollLeft: 0 };
    const attrs = { 'aria-pressed': 'false' };
    const button = {
      setAttribute: (key, value) => { attrs[key] = value; },
      focus: () => focused.push(name),
      closest: (selector) => (selector === '[data-enlarge]' ? button : node),
    };
    const node = { dataset: { enlargeCard: name }, scrollTop: 0, scrollLeft: 0, querySelectorAll: () => [list], contains: (other) => other === button || other === list };
    return { node, button, list, attrs };
  };
  const cards = { agents: card('agents'), graph: card('graph') };
  body.querySelector = (selector) => cards[selector.match(/data-enlarge-card="(\w+)"/)[1]].button;
  const doc = {
    addEventListener: (type, fn) => { listeners[type] = fn; },
    querySelector: (selector) => {
      if (selector === '.ws-main') return body;
      if (selector === '.qw-side') return { getBoundingClientRect: () => side };
      return overlay?.open ? {} : null;
    },
  };
  const win = { document: doc, innerWidth: 1344, scrollX: 0, scrollY: 320, scrollTo: (x, y) => scrolls.push([x, y]), addEventListener: (type, fn) => { listeners[type] = fn; } };
  enlarge.bind(win);
  const click = (name) => listeners.click({ target: cards[name].button });
  const key = (extra) => {
    const event = { key: 'Escape', defaultPrevented: false, isComposing: false, preventDefault() { this.defaultPrevented = true; }, ...extra };
    listeners.keydown(event);
    return event;
  };
  const focus = (target) => listeners.focusin({ target });
  return { body, cards, focused, style, scrolls, side, click, key, focus, listeners };
}

describe('enlarging a card', () => {
  test('marks the page body, presses the button and keeps focus on it', () => {
    const h = setup();
    h.click('agents');
    assert.equal(h.body.dataset.enlarged, 'agents');
    assert.equal(h.cards.agents.attrs['aria-pressed'], 'true');
    assert.deepEqual(h.focused, ['agents']);
  });

  test('the same button brings it back, with the scroll positions as they were', () => {
    const h = setup();
    h.cards.agents.list.scrollTop = 140;
    h.click('agents');
    h.cards.agents.list.scrollTop = 0;
    h.click('agents');
    assert.equal(h.body.dataset.enlarged, undefined);
    assert.equal(h.cards.agents.attrs['aria-pressed'], 'false');
    assert.equal(h.cards.agents.list.scrollTop, 140);
    assert.deepEqual(h.scrolls, [[0, 320]]);
    assert.deepEqual(h.focused, ['agents', 'agents']);
  });

  test('keeps only one card enlarged', () => {
    const h = setup();
    h.click('agents');
    h.click('graph');
    assert.equal(h.body.dataset.enlarged, 'graph');
    assert.equal(h.cards.agents.attrs['aria-pressed'], 'false');
  });

  test('Escape brings it back, but only when nothing is open above it', () => {
    const overlay = { open: true };
    const h = setup({ overlay });
    h.click('agents');
    h.key();
    assert.equal(h.body.dataset.enlarged, 'agents');
    overlay.open = false;
    h.key({ isComposing: true });
    assert.equal(h.body.dataset.enlarged, 'agents');
    h.key({ defaultPrevented: true });
    assert.equal(h.body.dataset.enlarged, 'agents');
    assert.equal(h.key().defaultPrevented, true);
    assert.equal(h.body.dataset.enlarged, undefined);
  });

  test('the filter shortcut brings it back so the menu is not hidden under it', () => {
    const h = setup();
    h.click('agents');
    h.key({ key: 'k', ctrlKey: true });
    assert.equal(h.body.dataset.enlarged, undefined);
  });

  test('does not let focus move behind the card', () => {
    const h = setup();
    h.click('agents');
    h.focus({ closest: () => ({}) });
    h.focus({ closest: () => null });
    h.focus(h.cards.agents.list);
    assert.deepEqual(h.focused, ['agents', 'agents']);
  });

  test('follows the navigation when the page is scrolled or resized', () => {
    const side = { width: 1344, right: 1344, bottom: 96 };
    const h = setup({ side });
    h.click('agents');
    side.bottom = 0;
    h.listeners.scroll();
    assert.equal(h.style.get('--ws-enlarge-top'), '0px');
    side.bottom = 40;
    h.listeners.resize();
    assert.equal(h.style.get('--ws-enlarge-top'), '40px');
  });

  for (const [name, side, top, left] of [
    ['beside a side bar', { width: 220, right: 220, bottom: 900 }, '0px', '220px'],
    ['under a top bar', { width: 1344, right: 1344, bottom: 96 }, '96px', '0px'],
  ]) {
    test(`fills the area ${name}`, () => {
      const h = setup({ side });
      h.click('agents');
      assert.deepEqual([h.style.get('--ws-enlarge-top'), h.style.get('--ws-enlarge-left')], [top, left]);
    });
  }
});
