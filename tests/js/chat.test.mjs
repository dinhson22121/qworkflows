import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');

const { INITIAL_STATE, applyEvent, reduceEvents, validateDraft, trimDraft, runeLength, errorLabel, decisionLabel } = chat;

function ev(seq, kind, fields = {}) {
  return { seq, kind, ...fields };
}

describe('validateDraft', () => {
  test('trims surrounding whitespace before validating', () => {
    const result = validateDraft('   hello  \n');
    assert.deepEqual(result, { ok: true, reason: '', text: 'hello' });
  });

  test('rejects blank drafts', () => {
    assert.equal(validateDraft(' \t\n').reason, 'empty');
    assert.equal(validateDraft(undefined).ok, false);
  });

  test('accepts exactly the maximum number of runes', () => {
    const text = 'a'.repeat(chat.MAX_MESSAGE_RUNES);
    assert.equal(validateDraft(text).ok, true);
  });

  test('counts runes rather than UTF-16 units', () => {
    const text = '😀'.repeat(3);
    assert.equal(runeLength(text), 3);
    assert.equal(validateDraft(text, 3).ok, true);
    assert.equal(validateDraft(text, 2).reason, 'too_long');
  });

  test('rejects text one rune over the limit', () => {
    const result = validateDraft('a'.repeat(chat.MAX_MESSAGE_RUNES + 1));
    assert.equal(result.ok, false);
    assert.equal(result.reason, 'too_long');
  });
});

describe('trimDraft', () => {
  test('returns an empty string for nullish input', () => {
    assert.equal(trimDraft(null), '');
  });
});

describe('applyEvent streaming', () => {
  test('accumulates assistant deltas into one in-progress row', () => {
    const state = reduceEvents([
      ev(1, 'assistant_delta', { text: 'Hel' }),
      ev(2, 'assistant_delta', { text: 'lo' }),
    ]);
    assert.equal(state.rows.length, 1);
    assert.deepEqual(
      { kind: state.rows[0].kind, text: state.rows[0].text, streaming: state.rows[0].streaming },
      { kind: 'assistant', text: 'Hello', streaming: true }
    );
  });

  test('final assistant text replaces the in-progress row text', () => {
    const state = reduceEvents([
      ev(1, 'assistant_delta', { text: 'draft' }),
      ev(2, 'assistant', { text: 'final answer' }),
    ]);
    assert.equal(state.rows.length, 1);
    assert.equal(state.rows[0].text, 'final answer');
    assert.equal(state.rows[0].streaming, false);
  });

  test('a final assistant event without deltas appends a finished row', () => {
    const state = reduceEvents([ev(1, 'assistant', { text: 'done' })]);
    assert.equal(state.rows[0].text, 'done');
    assert.equal(state.rows[0].streaming, false);
  });

  test('a new delta after a finished message starts a new row', () => {
    const state = reduceEvents([
      ev(1, 'assistant', { text: 'first' }),
      ev(2, 'assistant_delta', { text: 'second' }),
    ]);
    assert.equal(state.rows.length, 2);
    assert.equal(state.rows[1].text, 'second');
  });
});

describe('applyEvent tools and permissions', () => {
  test('pairs a tool result with its call by toolUseId', () => {
    const state = reduceEvents([
      ev(1, 'tool', { toolName: 'Bash', toolUseId: 'a', summary: 'go test' }),
      ev(2, 'tool', { toolName: 'Read', toolUseId: 'b', summary: 'main.go' }),
      ev(3, 'tool_result', { toolUseId: 'b', text: 'package main', isError: false }),
    ]);
    assert.equal(state.rows.length, 2);
    assert.equal(state.rows[0].result, null);
    assert.equal(state.rows[1].result, 'package main');
  });

  test('keeps the error flag on tool results', () => {
    const state = reduceEvents([
      ev(1, 'tool', { toolName: 'Bash', toolUseId: 'x', text: 'rm' }),
      ev(2, 'tool_result', { toolUseId: 'x', text: 'denied', isError: true }),
    ]);
    assert.equal(state.rows[0].isError, true);
    assert.equal(state.rows[0].args, 'rm');
  });

  test('orphan tool result becomes its own row', () => {
    const state = reduceEvents([ev(1, 'tool_result', { toolUseId: 'missing', text: 'out' })]);
    assert.equal(state.rows.length, 1);
    assert.equal(state.rows[0].kind, 'tool');
    assert.equal(state.rows[0].result, 'out');
  });

  test('pairs a permission decision with its request by requestId', () => {
    const state = reduceEvents([
      ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', summary: 'git push' }),
      ev(2, 'permission_decided', { requestId: 'r1', decision: 'allow' }),
    ]);
    assert.equal(state.rows.length, 1);
    assert.equal(state.rows[0].summary, 'git push');
    assert.equal(state.rows[0].decision, 'allow');
  });

  test('does not duplicate a permission request seen twice', () => {
    const state = reduceEvents([
      ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', summary: 'x' }),
      ev(2, 'permission', { requestId: 'r1', toolName: 'Bash', summary: 'x' }),
    ]);
    assert.equal(state.rows.length, 1);
  });

  test('orphan permission decision still records the outcome', () => {
    const state = reduceEvents([ev(1, 'permission_decided', { requestId: 'late', decision: 'deny' })]);
    assert.equal(state.rows[0].kind, 'permission');
    assert.equal(state.rows[0].decision, 'deny');
  });
});

describe('applyEvent user, status and error rows', () => {
  test('appends user, status and error rows in order', () => {
    const state = reduceEvents([
      ev(1, 'user', { text: 'hi' }),
      ev(2, 'status', { text: 'busy' }),
      ev(3, 'error', { text: 'boom' }),
    ]);
    assert.deepEqual(state.rows.map((row) => row.kind), ['user', 'status', 'error']);
    assert.equal(state.rows[2].text, 'boom');
  });
});

describe('applyEvent sequencing', () => {
  test('ignores events at or below the last seen sequence', () => {
    const state = reduceEvents([ev(1, 'user', { text: 'once' }), ev(1, 'user', { text: 'once' })]);
    assert.equal(state.rows.length, 1);
    assert.equal(state.lastSeq, 1);
  });

  test('ignores events without an integer seq', () => {
    const state = applyEvent(INITIAL_STATE, { kind: 'user', text: 'no seq' });
    assert.equal(state, INITIAL_STATE);
  });

  test('ignores unknown kinds but advances the sequence', () => {
    const state = applyEvent(INITIAL_STATE, ev(4, 'mystery'));
    assert.equal(state.rows.length, 0);
    assert.equal(state.lastSeq, 4);
  });

  test('does not mutate previous state', () => {
    const before = applyEvent(INITIAL_STATE, ev(1, 'assistant_delta', { text: 'a' }));
    const after = applyEvent(before, ev(2, 'assistant_delta', { text: 'b' }));
    assert.equal(before.rows[0].text, 'a');
    assert.equal(after.rows[0].text, 'ab');
  });
});

describe('labels', () => {
  const labels = {
    'chat.error.generic': 'Có lỗi',
    'chat.error.session_stopped': 'Đã dừng',
    'chat.decision.allow': 'Đã cho phép',
  };

  test('maps a known error code to its label', () => {
    assert.equal(errorLabel(labels, 'session_stopped'), 'Đã dừng');
  });

  test('falls back to the generic error label for unknown codes', () => {
    assert.equal(errorLabel(labels, 'weird_code'), 'Có lỗi');
  });

  test('returns an empty string when no label exists', () => {
    assert.equal(errorLabel({}, 'anything'), '');
  });

  test('maps a decision to its label and keeps unknown decisions raw', () => {
    assert.equal(decisionLabel(labels, 'allow'), 'Đã cho phép');
    assert.equal(decisionLabel(labels, 'other'), 'other');
  });
});
