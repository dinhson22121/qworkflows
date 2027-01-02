import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const radar = require('../../internal/platform/web/assets/static/workspace_radar.js');

function setup(stored, { blocked = false, narrow = false } = {}) {
  const listeners = {};
  const attrs = {};
  const saved = new Map(stored ? [['qw_graph_view', stored]] : []);
  const mediaListeners = [];
  let matches = narrow;
  const button = (choice) => {
    const own = {};
    const node = {
      dataset: { graphChoice: choice },
      own,
      setAttribute: (name, value) => { own[name] = value; },
      closest: () => node,
    };
    return node;
  };
  const buttons = [button('radar'), button('3d'), button('tree')];
  const win = {
    document: {
      documentElement: { setAttribute: (name, value) => { attrs[name] = value; } },
      querySelectorAll: () => buttons,
      addEventListener: (name, handler) => { listeners[name] = handler; },
    },
    matchMedia: () => ({
      get matches() { return matches; },
      addEventListener: (_type, fn) => { mediaListeners.push(fn); },
    }),
    get localStorage() {
      if (blocked) throw new Error('blocked');
      return { getItem: (key) => saved.get(key) ?? null, setItem: (key, value) => saved.set(key, value) };
    },
  };
  radar.bind(win);
  const setNarrow = (value) => {
    matches = value;
    mediaListeners.forEach((fn) => fn());
  };
  return { listeners, attrs, saved, buttons, setNarrow };
}

test('starts with the radar and ignores an unknown stored value', () => {
  assert.equal(setup().attrs['data-graph-view'], 'radar');
  assert.equal(setup('cube').attrs['data-graph-view'], 'radar');
});

test('remembers the chosen view and marks its button after a refresh', () => {
  const page = setup();
  page.listeners.click({ target: page.buttons[2] });
  assert.equal(page.saved.get('qw_graph_view'), 'tree');
  page.buttons[2].setAttribute('aria-pressed', 'false');
  page.listeners['qw:refreshed']();
  assert.equal(page.buttons[2].own['aria-pressed'], 'true');
  assert.equal(page.buttons[0].own['aria-pressed'], 'false');
  assert.equal(setup('tree').attrs['data-graph-view'], 'tree');
});

test('supports 3d view and falls back to flat radar on narrow screens without losing stored choice', () => {
  const page = setup('3d', { narrow: true });
  assert.equal(page.attrs['data-graph-view'], 'radar');
  assert.equal(page.saved.get('qw_graph_view'), '3d');
  page.setNarrow(false);
  assert.equal(page.attrs['data-graph-view'], '3d');
  assert.equal(page.buttons[1].own['aria-pressed'], 'true');
});

test('still switches when storage is blocked', () => {
  const page = setup(null, { blocked: true });
  page.listeners.click({ target: page.buttons[2] });
  assert.equal(page.attrs['data-graph-view'], 'tree');
});

test('ignores clicks elsewhere', () => {
  const page = setup();
  page.listeners.click({ target: { closest: () => null } });
  assert.equal(page.attrs['data-graph-view'], 'radar');
});

test('nothing inside a radar card gets its own layer, Safari draws those without the scale of the picture', () => {
  const css = readFileSync(new URL('../../internal/platform/web/assets/static/workspace_radar.css', import.meta.url), 'utf8');
  const cardRules = [...css.matchAll(/([^{}]*\.radar-(?:card|team|mark|body|title|type|model|sep|meta|task|status|state|tool|more)[^{}]*)\{([^{}]*)\}/g)];

  assert.ok(cardRules.length > 10);
  for (const [, selector, body] of cardRules) {
    assert.doesNotMatch(body, /(?:^|\s)(?:position|opacity|transform|filter|will-change)\s*:/, selector.trim());
  }
});
