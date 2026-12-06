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

function fakeRow(search) {
  return { dataset: { search }, classList: fakeClassList() };
}

function fakeInput(value) {
  const listeners = [];
  return {
    value,
    addEventListener(type, handler) {
      listeners.push({ type, handler });
    },
    fire(type) {
      listeners.filter((l) => l.type === type).forEach((l) => l.handler());
    },
  };
}

function fakeMutationObserver(log) {
  return class {
    constructor(callback) {
      this.callback = callback;
      log.observer = this;
    }
    observe(target, options) {
      log.target = target;
      log.options = options;
    }
  };
}

function fakeDocument({ input, live, rows }) {
  return {
    getElementById(id) {
      if (id === 'agent-search') {
        return input;
      }
      if (id === 'live') {
        return live;
      }
      return null;
    },
    querySelectorAll(selector) {
      assert.equal(selector, '.ws-agent-row');
      return rows;
    },
  };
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

describe('filterRows', () => {
  const rows = [
    { id: 'a', search: 'qa tdd-guide Verify feature A' },
    { id: 'b', search: 'dev general-purpose Sinh code' },
  ];

  test('marks every row visible for an empty query', () => {
    const result = workspace.filterRows(rows, '   ');
    assert.deepEqual(result.map((r) => r.visible), [true, true]);
  });

  test('matches case-insensitively as a substring', () => {
    const result = workspace.filterRows(rows, 'TDD');
    assert.deepEqual(result.map((r) => r.visible), [true, false]);
  });

  test('hides every row when nothing matches', () => {
    const result = workspace.filterRows(rows, 'zzz');
    assert.deepEqual(result.map((r) => r.visible), [false, false]);
  });

  test('does not mutate the input rows', () => {
    workspace.filterRows(rows, 'dev');
    assert.equal('visible' in rows[0], false);
  });

  test('treats a missing search field as empty text', () => {
    const result = workspace.filterRows([{ id: 'x' }], 'anything');
    assert.deepEqual(result.map((r) => r.visible), [false]);
  });
});

describe('collectRows', () => {
  test('reads the data-search attribute of each row node', () => {
    const rows = [fakeRow('qa lead'), { dataset: {}, classList: fakeClassList() }];
    const doc = fakeDocument({ input: fakeInput(''), live: null, rows });
    const collected = workspace.collectRows(doc);
    assert.deepEqual(collected.map((r) => r.search), ['qa lead', '']);
  });
});

describe('applyFilter', () => {
  test('toggles the hidden class on non-matching rows only', () => {
    const rows = [fakeRow('qa lead'), fakeRow('dev worker')];
    const doc = fakeDocument({ input: fakeInput(''), live: null, rows });
    workspace.applyFilter(doc, 'dev');
    assert.equal(rows[0].classList.classes.has('is-hidden'), true);
    assert.equal(rows[1].classList.classes.has('is-hidden'), false);
  });
});

describe('bind', () => {
  test('returns null when the search input or live region is missing', () => {
    const doc = fakeDocument({ input: null, live: {}, rows: [] });
    assert.equal(workspace.bind({ document: doc, MutationObserver: class {} }), null);
  });

  test('filters on input and observes live childList changes', () => {
    const log = {};
    const input = fakeInput('dev');
    const live = { id: 'live' };
    const rows = [fakeRow('qa'), fakeRow('dev')];
    const doc = fakeDocument({ input, live, rows });
    const observer = workspace.bind({ document: doc, MutationObserver: fakeMutationObserver(log) });

    assert.equal(rows[0].classList.classes.has('is-hidden'), true);
    assert.equal(rows[1].classList.classes.has('is-hidden'), false);
    assert.equal(log.target, live);
    assert.deepEqual(log.options, { childList: true, subtree: true });

    input.value = 'qa';
    input.fire('input');
    assert.equal(rows[0].classList.classes.has('is-hidden'), false);
    assert.equal(rows[1].classList.classes.has('is-hidden'), true);

    assert.equal(observer, log.observer);
  });
});
