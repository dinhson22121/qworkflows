import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const radar = require('../../internal/platform/web/assets/static/workspace_radar.js');

function setup(stored, { blocked = false } = {}) {
  const listeners = {};
  const attrs = {};
  const saved = new Map(stored ? [['qw_graph_view', stored]] : []);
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
  const buttons = [button('radar'), button('tree')];
  const win = {
    document: {
      documentElement: { setAttribute: (name, value) => { attrs[name] = value; } },
      querySelectorAll: () => buttons,
      addEventListener: (name, handler) => { listeners[name] = handler; },
    },
    get localStorage() {
      if (blocked) throw new Error('blocked');
      return { getItem: (key) => saved.get(key) ?? null, setItem: (key, value) => saved.set(key, value) };
    },
  };
  radar.bind(win);
  return { listeners, attrs, saved, buttons };
}

test('starts with the radar and ignores an unknown stored value', () => {
  assert.equal(setup().attrs['data-graph-view'], 'radar');
  assert.equal(setup('cube').attrs['data-graph-view'], 'radar');
});

test('remembers the chosen view and marks its button after a refresh', () => {
  const page = setup();
  page.listeners.click({ target: page.buttons[1] });
  assert.equal(page.saved.get('qw_graph_view'), 'tree');
  page.buttons[1].setAttribute('aria-pressed', 'false');
  page.listeners['qw:refreshed']();
  assert.equal(page.buttons[1].own['aria-pressed'], 'true');
  assert.equal(page.buttons[0].own['aria-pressed'], 'false');
  assert.equal(setup('tree').attrs['data-graph-view'], 'tree');
});

test('still switches when storage is blocked', () => {
  const page = setup(null, { blocked: true });
  page.listeners.click({ target: page.buttons[1] });
  assert.equal(page.attrs['data-graph-view'], 'tree');
});

test('ignores clicks elsewhere', () => {
  const page = setup();
  page.listeners.click({ target: { closest: () => null } });
  assert.equal(page.attrs['data-graph-view'], 'radar');
});
