import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const workspace = require('../../internal/platform/web/assets/static/workspace.js');

function fakeClassList() {
  const classes = new Set();
  return {
    classes,
    toggle(name, force) {
      const on = force ?? !classes.has(name);
      if (on) {
        classes.add(name);
      } else {
        classes.delete(name);
      }
    },
  };
}

function fakeRow(dataset) {
  return { dataset, classList: fakeClassList() };
}

describe('normalize', () => {
  test('trims and lowercases text', () => {
    assert.equal(workspace.normalize('  QA Team '), 'qa team');
  });

  test('treats null and undefined as an empty string', () => {
    assert.equal(workspace.normalize(null), '');
    assert.equal(workspace.normalize(undefined), '');
  });
});

describe('matchesRow', () => {
  const row = { search: 'General Haiku claude-haiku-4-5', tone: 'working', family: 'haiku' };

  test('empty filter matches every row', () => {
    assert.equal(workspace.matchesRow(row, { query: '', status: '', family: '' }), true);
  });

  test('query matches the search text case-insensitively', () => {
    assert.equal(workspace.matchesRow(row, { query: 'HAIKU', status: '', family: '' }), true);
    assert.equal(workspace.matchesRow(row, { query: 'opus', status: '', family: '' }), false);
  });

  test('status filter compares the activity tone', () => {
    assert.equal(workspace.matchesRow(row, { query: '', status: 'working', family: '' }), true);
    assert.equal(workspace.matchesRow(row, { query: '', status: 'replied', family: '' }), false);
  });

  test('family filter compares the model family', () => {
    assert.equal(workspace.matchesRow(row, { query: '', status: '', family: 'sonnet' }), false);
    assert.equal(workspace.matchesRow(row, { query: '', status: '', family: 'haiku' }), true);
  });

  test('all filters must match together', () => {
    assert.equal(workspace.matchesRow(row, { query: 'general', status: 'working', family: 'haiku' }), true);
    assert.equal(workspace.matchesRow(row, { query: 'general', status: 'replied', family: 'haiku' }), false);
  });
});

describe('countActive', () => {
  test('counts each filter that is set once', () => {
    assert.equal(workspace.countActive({ query: ' ', status: 'working', family: '' }), 1);
    assert.equal(workspace.countActive({ query: 'x', status: 'working', family: 'opus' }), 3);
    assert.equal(workspace.countActive({ query: '', status: '', family: '' }), 0);
  });
});

describe('applyFilter', () => {
  test('hides rows that do not match and shows the others again', () => {
    const rows = [fakeRow({ search: 'alpha', tone: 'working', family: 'opus' }), fakeRow({ search: 'beta', tone: 'replied', family: 'haiku' })];
    const doc = { querySelectorAll: (selector) => {
      assert.equal(selector, 'a[data-search]');
      return rows;
    } };

    workspace.applyFilter(doc, { query: 'alpha', status: '', family: '' });
    assert.equal(rows[0].classList.classes.has('is-hidden'), false);
    assert.equal(rows[1].classList.classes.has('is-hidden'), true);

    workspace.applyFilter(doc, { query: '', status: '', family: '' });
    assert.equal(rows[1].classList.classes.has('is-hidden'), false);
  });
});

describe('isShortcut', () => {
  test('accepts Cmd+K and Ctrl+K in either case', () => {
    assert.equal(workspace.isShortcut({ key: 'k', metaKey: true }), true);
    assert.equal(workspace.isShortcut({ key: 'K', ctrlKey: true }), true);
  });

  test('rejects plain k and combinations with Alt or Shift', () => {
    assert.equal(workspace.isShortcut({ key: 'k' }), false);
    assert.equal(workspace.isShortcut({ key: 'k', ctrlKey: true, altKey: true }), false);
    assert.equal(workspace.isShortcut({ key: 'k', metaKey: true, shiftKey: true }), false);
    assert.equal(workspace.isShortcut({ key: 'j', metaKey: true }), false);
  });
});

describe('shortcutLabel', () => {
  test('shows the Mac symbol on Apple platforms and Ctrl K elsewhere', () => {
    const labels = { mac: '⌘K', other: 'Ctrl K' };
    assert.equal(workspace.shortcutLabel('MacIntel', labels), '⌘K');
    assert.equal(workspace.shortcutLabel('Win32', labels), 'Ctrl K');
    assert.equal(workspace.shortcutLabel(undefined, labels), 'Ctrl K');
  });
});

describe('nextPaused', () => {
  test('uses the stored choice first', () => {
    assert.equal(workspace.nextPaused('1', false), true);
    assert.equal(workspace.nextPaused('0', true), false);
  });

  test('starts paused under reduced motion when nothing is stored', () => {
    assert.equal(workspace.nextPaused(null, true), true);
    assert.equal(workspace.nextPaused(null, false), false);
  });
});

describe('readFilterFromForm', () => {
  test('reads the query and the checked radio values', () => {
    const doc = {
      getElementById: () => ({ value: 'agent' }),
      querySelector: (selector) => (selector.includes('ws-status') ? { value: 'thinking' } : { value: 'sonnet' }),
    };
    assert.deepEqual(workspace.readFilterFromForm(doc), { query: 'agent', status: 'thinking', family: 'sonnet' });
  });
});

describe('bind', () => {
  test('returns null without a live region', () => {
    const doc = { getElementById: () => null };
    assert.equal(workspace.bind({ document: doc }), null);
  });

  test('wires the shortcut to focus and open the filter menu', () => {
    const listeners = {};
    const input = { value: '', focused: false, selected: false, listeners: {}, addEventListener() {}, focus() { this.focused = true; }, select() { this.selected = true; } };
    const menu = { hidden: true, contains: () => false };
    const toggle = { classList: fakeClassList(), setAttribute() {}, addEventListener() {}, focus() {} };
    const elements = { 'agent-search': input, 'ws-filter-menu': menu, 'ws-filter-toggle': toggle, live: { childList: true } };
    const doc = {
      getElementById: (id) => elements[id] ?? null,
      querySelectorAll: () => [],
      addEventListener: (type, handler) => { listeners[type] = handler; },
    };
    const event = { key: 'k', metaKey: true, prevented: false, preventDefault() { this.prevented = true; } };

    workspace.bind({ document: doc, navigator: { platform: 'MacIntel' }, location: { search: '' } });
    listeners.keydown(event);

    assert.equal(event.prevented, true);
    assert.equal(menu.hidden, false);
    assert.equal(input.focused && input.selected, true);
  });
});

describe('filter toggle click', () => {
  test('keeps the menu open when the click lands on the icon inside the toggle', () => {
    const listeners = {};
    const icon = { nodeType: 1 };
    const menu = { hidden: false, contains: () => false };
    const toggle = { classList: fakeClassList(), setAttribute() {}, addEventListener() {}, focus() {}, contains: (node) => node === icon };
    const elements = { 'ws-filter-menu': menu, 'ws-filter-toggle': toggle, live: { childList: true } };
    const doc = {
      getElementById: (id) => elements[id] ?? null,
      querySelectorAll: () => [],
      addEventListener: (type, handler) => { listeners[type] = handler; },
    };

    workspace.bind({ document: doc, navigator: { platform: 'MacIntel' }, location: { search: '' } });
    listeners.click({ target: icon });

    assert.equal(menu.hidden, false);
  });
});

describe('filter across live refreshes', () => {
  test('re-applies the active filter when a refresh re-renders the rows', () => {
    const listeners = {};
    const rows = [
      { dataset: { search: 'alpha', tone: '', family: '' }, classList: fakeClassList() },
      { dataset: { search: 'beta', tone: '', family: '' }, classList: fakeClassList() },
    ];
    const input = { value: '', addEventListener(type, handler) { this.onInput = handler; } };
    const elements = { 'agent-search': input, live: { childList: true } };
    const doc = {
      getElementById: (id) => elements[id] ?? null,
      querySelectorAll: (selector) => (selector === 'a[data-search]' ? rows : []),
      addEventListener: (type, handler) => { listeners[type] = handler; },
    };

    workspace.bind({ document: doc, navigator: { platform: 'MacIntel' }, location: { search: '' } });
    input.value = 'alpha';
    input.onInput();
    rows.forEach((row) => row.classList.classes.delete('is-hidden'));
    listeners['qw:refreshed']();

    assert.equal(rows[0].classList.classes.has('is-hidden'), false);
    assert.equal(rows[1].classList.classes.has('is-hidden'), true);
  });
});

describe('nextWave', () => {
  test('waves when an agent starts waiting for approval', () => {
    assert.equal(workspace.nextWave('working', 'waiting'), true);
  });

  test('waves when an agent finishes', () => {
    assert.equal(workspace.nextWave('working', 'finished'), true);
  });

  test('does not wave when the situation is unchanged', () => {
    assert.equal(workspace.nextWave('waiting', 'waiting'), false);
  });

  test('does not wave for working or idle situations', () => {
    assert.equal(workspace.nextWave('idle', 'working'), false);
    assert.equal(workspace.nextWave('working', 'idle'), false);
  });
});
