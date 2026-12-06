import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const typing = require('../../internal/platform/web/assets/static/typing.js');

const constantRandom = (value) => () => value;

describe('chunkSize', () => {
  test('returns the minimum chunk when random yields 0', () => {
    assert.equal(typing.chunkSize(constantRandom(0)), 2);
  });

  test('returns the maximum chunk when random yields just under 1', () => {
    assert.equal(typing.chunkSize(constantRandom(0.999)), 4);
  });

  test('returns a middle chunk for a mid-range random value', () => {
    assert.equal(typing.chunkSize(constantRandom(0.5)), 3);
  });

  test('stays within 2..4 for many samples', () => {
    for (let i = 0; i < 1000; i += 1) {
      const size = typing.chunkSize(() => i / 1000);
      assert.ok(Number.isInteger(size));
      assert.ok(size >= 2 && size <= 4, `out of range: ${size}`);
    }
  });

  test('clamps when random returns exactly 1', () => {
    assert.equal(typing.chunkSize(constantRandom(1)), 4);
  });
});

describe('nextChunk', () => {
  test('advances by the minimum chunk when random is 0', () => {
    assert.equal(typing.nextChunk('hello world', 0, constantRandom(0)), 2);
  });

  test('advances by the maximum chunk when random is 0.999', () => {
    assert.equal(typing.nextChunk('hello world', 0, constantRandom(0.999)), 4);
  });

  test('never moves beyond the text length', () => {
    assert.equal(typing.nextChunk('ab', 1, constantRandom(0.999)), 2);
  });

  test('returns zero for empty text', () => {
    assert.equal(typing.nextChunk('', 0, constantRandom(0.5)), 0);
  });

  test('stays at the length once fully shown', () => {
    assert.equal(typing.nextChunk('abc', 3, constantRandom(0)), 3);
  });
});

describe('isTyping', () => {
  test('is true while characters remain hidden', () => {
    assert.equal(typing.isTyping(0, 5), true);
  });

  test('is false when all characters are shown', () => {
    assert.equal(typing.isTyping(5, 5), false);
  });

  test('is false when shown exceeds total', () => {
    assert.equal(typing.isTyping(6, 5), false);
  });

  test('is false for empty text', () => {
    assert.equal(typing.isTyping(0, 0), false);
  });
});

describe('summarizeResult', () => {
  test('reports zero lines for an empty result', () => {
    assert.deepEqual(typing.summarizeResult(''), { lines: 0, preview: '', collapsed: false });
  });

  test('reports a single uncollapsed line', () => {
    assert.deepEqual(typing.summarizeResult('single'), {
      lines: 1,
      preview: 'single',
      collapsed: false,
    });
  });

  test('collapses a 20 line result and previews its first line', () => {
    const text = Array.from({ length: 20 }, (_, i) => `line ${i + 1}`).join('\n');
    const summary = typing.summarizeResult(text);
    assert.equal(summary.lines, 20);
    assert.equal(summary.preview, 'line 1');
    assert.equal(summary.collapsed, true);
  });

  test('does not collapse exactly six lines', () => {
    assert.equal(typing.summarizeResult('1\n2\n3\n4\n5\n6').collapsed, false);
  });

  test('collapses seven lines', () => {
    assert.equal(typing.summarizeResult('1\n2\n3\n4\n5\n6\n7').collapsed, true);
  });

  test('honours a custom collapse threshold', () => {
    assert.equal(typing.summarizeResult('1\n2\n3', 2).collapsed, true);
  });

  test('ignores trailing newlines when counting lines', () => {
    assert.equal(typing.summarizeResult('a\nb\n').lines, 2);
  });

  test('truncates a long first line to 80 characters with an ellipsis', () => {
    const preview = typing.summarizeResult('x'.repeat(200)).preview;
    assert.equal(preview.length, 80);
    assert.equal(preview.endsWith('…'), true);
  });

  test('keeps a first line of exactly 80 characters intact', () => {
    const line = 'y'.repeat(80);
    assert.equal(typing.summarizeResult(line).preview, line);
  });

  test('handles CRLF line endings', () => {
    assert.equal(typing.summarizeResult('a\r\nb\r\nc').lines, 3);
  });
});

describe('isWithinBacklog', () => {
  test('accepts a backlog exactly at the limit', () => {
    assert.equal(typing.isWithinBacklog(40, 40), true);
  });

  test('rejects a backlog one row above the limit', () => {
    assert.equal(typing.isWithinBacklog(41, 40), false);
  });

  test('accepts an empty backlog', () => {
    assert.equal(typing.isWithinBacklog(0, 40), true);
  });
});

describe('formatLines', () => {
  test('replaces the %d placeholder with the count', () => {
    assert.equal(typing.formatLines('%d lines (click to open)', 3), '3 lines (click to open)');
  });

  test('returns the template unchanged when it has no placeholder', () => {
    assert.equal(typing.formatLines('no placeholder', 3), 'no placeholder');
  });

  test('formats zero', () => {
    assert.equal(typing.formatLines('%d lines', 0), '0 lines');
  });
});

describe('prefersReducedMotion', () => {
  test('returns true when the reduce query matches', () => {
    const queries = [];
    const win = {
      matchMedia(query) {
        queries.push(query);
        return { matches: true };
      },
    };
    assert.equal(typing.prefersReducedMotion(win), true);
    assert.deepEqual(queries, ['(prefers-reduced-motion: reduce)']);
  });

  test('returns false when the reduce query does not match', () => {
    const win = { matchMedia: () => ({ matches: false }) };
    assert.equal(typing.prefersReducedMotion(win), false);
  });

  test('returns false when matchMedia is missing', () => {
    assert.equal(typing.prefersReducedMotion({}), false);
  });

  test('returns false when matchMedia throws', () => {
    const win = {
      matchMedia() {
        throw new Error('unsupported');
      },
    };
    assert.equal(typing.prefersReducedMotion(win), false);
  });

  test('returns false when no window is given', () => {
    assert.equal(typing.prefersReducedMotion(undefined), false);
  });
});

describe('module exposure', () => {
  test('exports every pure function on globalThis.QWTyping', () => {
    assert.equal(globalThis.QWTyping, typing);
    for (const name of ['chunkSize', 'nextChunk', 'isTyping', 'isWithinBacklog', 'summarizeResult', 'formatLines', 'prefersReducedMotion']) {
      assert.equal(typeof typing[name], 'function', name);
    }
  });
});
