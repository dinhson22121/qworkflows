import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
require('../../internal/platform/web/assets/static/chat.js');
const page = require('../../internal/platform/web/assets/static/chat_page.js');

function fakeItem(search) {
  const classes = new Set();
  return {
    search,
    classes,
    getAttribute: (name) => (name === 'data-search' ? search : null),
    classList: {
      toggle: (name, on) => { if (on) classes.add(name); else classes.delete(name); },
      contains: (name) => classes.has(name),
    },
  };
}

function fakeDoc(items, emptyNode) {
  return {
    querySelectorAll: (sel) => (sel === '.chat-thread[data-search]' ? items : []),
    getElementById: (id) => (id === 'chat-search-empty' ? emptyNode : null),
  };
}

describe('chat page search', () => {
  test('normalizes case and surrounding spaces', () => {
    assert.equal(page.normalize('  QES-149 '), 'qes-149');
    assert.equal(page.normalize(null), '');
  });

  test('matches an empty query and any substring of the thread search text', () => {
    assert.equal(page.matchesThread('opus thiepmoi qes-149', ''), true);
    assert.equal(page.matchesThread('opus thiepmoi qes-149', 'THIEP'), true);
    assert.equal(page.matchesThread('opus thiepmoi qes-149', 'haiku'), false);
  });

  test('hides non-matching threads and shows the empty notice when none match', () => {
    const match = fakeItem('lead · opus linhtinh');
    const other = fakeItem('qes-143 haiku');
    const empty = { hidden: true };
    const doc = fakeDoc([match, other], empty);

    page.applySearch(doc, 'linhtinh');
    assert.equal(other.classes.has('is-hidden'), true);
    assert.equal(match.classes.has('is-hidden'), false);
    assert.equal(empty.hidden, true);

    page.applySearch(doc, 'nothing matches this');
    assert.equal(match.classes.has('is-hidden'), true);
    assert.equal(empty.hidden, false);
  });

  test('keeps the no-match notice hidden when there are no threads at all', () => {
    const empty = { hidden: false };
    page.applySearch(fakeDoc([], empty), 'anything');
    assert.equal(empty.hidden, true);
  });
});

describe('chat page throttle', () => {
  test('runs the task once per window however many events arrive', () => {
    const scheduled = [];
    const win = { setTimeout: (fn) => { scheduled.push(fn); return scheduled.length; } };
    let runs = 0;
    const schedule = page.createThrottle(() => { runs += 1; }, win);

    schedule();
    schedule();
    schedule();
    assert.equal(scheduled.length, 1);
    scheduled[0]();
    assert.equal(runs, 1);

    schedule();
    assert.equal(scheduled.length, 2);
  });
});
