import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');

const { INITIAL_STATE, applyEvent, reduceEvents, validateDraft, trimDraft, runeLength, errorLabel, decisionLabel, previewOf, needsExpansion, canAllow } = chat;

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

describe('permission detail', () => {
  const DANGEROUS = 'rm -rf ~/work';

  function multilineCommand(safeLines) {
    const safe = Array.from({ length: safeLines }, (_, i) => `echo step ${i}`);
    return [...safe, DANGEROUS].join('\n');
  }

  test('keeps newlines and the full command on the permission row', () => {
    const state = reduceEvents([
      ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', summary: 'run', detail: 'echo done\nrm -rf ~/work' }),
    ]);
    assert.equal(state.rows[0].detail, 'echo done\nrm -rf ~/work');
    assert.equal(state.rows[0].detailTruncated, false);
  });

  test('carries the server truncation flag onto the row', () => {
    const state = reduceEvents([
      ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', detail: 'echo', detailTruncated: true }),
    ]);
    assert.equal(state.rows[0].detailTruncated, true);
  });

  test('hides a dangerous second line that sits beyond the preview', () => {
    const detail = multilineCommand(12);
    assert.equal(needsExpansion(detail, false), true);
    assert.equal(previewOf(detail).includes(DANGEROUS), false);
  });

  test('shows the dangerous line in the preview when it is within the line limit', () => {
    const detail = multilineCommand(3);
    assert.equal(needsExpansion(detail, false), false);
    assert.equal(previewOf(detail).includes(DANGEROUS), true);
  });

  test('a long single line needs expansion and its preview is capped by characters', () => {
    const detail = 'x'.repeat(1000);
    assert.equal(needsExpansion(detail, false), true);
    assert.equal(previewOf(detail).length, 600);
  });

  test('a single line exactly at the character limit does not need expansion', () => {
    assert.equal(needsExpansion('y'.repeat(600), false), false);
    assert.equal(needsExpansion('y'.repeat(601), false), true);
  });

  test('caps the preview by code points so emoji are not split', () => {
    const detail = '😀'.repeat(700);
    assert.equal(Array.from(previewOf(detail)).length, 600);
  });

  test('a short detail needs no expansion and previews as itself', () => {
    const detail = 'git status\ngit diff';
    assert.equal(needsExpansion(detail, false), false);
    assert.equal(previewOf(detail), detail);
  });

  test('an empty detail needs no expansion', () => {
    assert.equal(needsExpansion('', false), false);
    assert.equal(needsExpansion(undefined, undefined), false);
  });

  test('a truncated flag forces expansion even for a short detail', () => {
    assert.equal(needsExpansion('echo ok', true), true);
  });

  test('preview of a long multi-line detail is a strict subset of the full text', () => {
    const detail = multilineCommand(20);
    assert.notEqual(previewOf(detail), detail);
  });
});

describe('canAllow', () => {
  const LONG = 'z'.repeat(1000);

  test('a truncated detail never allows, even after expansion', () => {
    assert.equal(canAllow('echo ok', true, false), false);
    assert.equal(canAllow('echo ok', true, true), false);
    assert.equal(canAllow(LONG, true, true), false);
  });

  test('a long detail stays blocked until it is expanded', () => {
    assert.equal(canAllow(LONG, false, false), false);
    assert.equal(canAllow(LONG, false, true), true);
  });

  test('a short untruncated detail allows without expansion', () => {
    assert.equal(canAllow('git status', false, false), true);
    assert.equal(canAllow(undefined, undefined, false), true);
  });
});

describe('permission redaction and truncation flags', () => {
  test('records the redacted flag on the permission row', () => {
    const state = reduceEvents([
      ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', detail: 'export K=[x]', detailRedacted: true }),
    ]);
    assert.equal(state.rows[0].detailRedacted, true);
  });

  test('defaults the redacted flag to false when the server omits it', () => {
    const state = reduceEvents([ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', detail: 'ls' })]);
    assert.equal(state.rows[0].detailRedacted, false);
  });

  test('keeps the truncated and redacted flags independent', () => {
    const state = reduceEvents([
      ev(1, 'permission', { requestId: 'r1', detail: 'x', detailTruncated: true, detailRedacted: false }),
    ]);
    assert.deepEqual(
      { truncated: state.rows[0].detailTruncated, redacted: state.rows[0].detailRedacted },
      { truncated: true, redacted: false }
    );
  });

  test('an orphan decision row carries a false redacted flag', () => {
    const state = reduceEvents([ev(1, 'permission_decided', { requestId: 'late', decision: 'allow' })]);
    assert.equal(state.rows[0].detailRedacted, false);
  });
});
