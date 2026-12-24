import { readFileSync } from 'node:fs';
process.env.TZ = 'UTC';
import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
import { createDocument, el } from './fake_dom.mjs';
const chat = require('../../internal/platform/web/assets/static/chat.js');

const { INITIAL_STATE, applyEvent, reduceEvents, validateDraft, trimDraft, runeLength, errorLabel, eventLabel, decisionLabel, previewOf, needsExpansion, canAllow, canSend } = chat;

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

describe('applyEvent closes the streaming row on non-delta events', () => {
  test('a tool call between deltas splits them into two assistant rows', () => {
    const state = reduceEvents([
      ev(1, 'assistant_delta', { text: 'a' }),
      ev(2, 'assistant_delta', { text: 'b' }),
      ev(3, 'tool', { toolName: 'Bash', toolUseId: 't1', summary: 'ls' }),
      ev(4, 'assistant_delta', { text: 'c' }),
    ]);
    assert.deepEqual(state.rows.map((row) => row.kind), ['assistant', 'tool', 'assistant']);
    assert.deepEqual(
      { text: state.rows[0].text, streaming: state.rows[0].streaming },
      { text: 'ab', streaming: false }
    );
    assert.deepEqual({ text: state.rows[2].text, streaming: state.rows[2].streaming }, { text: 'c', streaming: true });
  });

  test('a status event between deltas starts a new assistant row', () => {
    const state = reduceEvents([
      ev(1, 'assistant_delta', { text: 'x' }),
      ev(2, 'status', { text: 'busy' }),
      ev(3, 'assistant_delta', { text: 'y' }),
    ]);
    assert.deepEqual(state.rows.map((row) => row.kind), ['assistant', 'status', 'assistant']);
    assert.equal(state.rows[0].streaming, false);
    assert.equal(state.rows[2].text, 'y');
  });

  test('a final assistant text closes only the currently open streaming row', () => {
    const state = reduceEvents([
      ev(1, 'assistant_delta', { text: 'before' }),
      ev(2, 'tool', { toolName: 'Read', toolUseId: 't1' }),
      ev(3, 'assistant_delta', { text: 'draft' }),
      ev(4, 'assistant', { text: 'final' }),
    ]);
    assert.deepEqual(state.rows.map((row) => row.kind), ['assistant', 'tool', 'assistant']);
    assert.equal(state.rows[0].text, 'before');
    assert.equal(state.rows[2].text, 'final');
    assert.equal(state.rows[2].streaming, false);
  });

  test('an unknown kind leaves the streaming row open', () => {
    const state = reduceEvents([
      ev(1, 'assistant_delta', { text: 'a' }),
      ev(2, 'mystery'),
      ev(3, 'assistant_delta', { text: 'b' }),
    ]);
    assert.equal(state.rows.length, 1);
    assert.equal(state.rows[0].text, 'ab');
  });
});

describe('canSend', () => {
  test('allows sending when the lead is idle and no POST is in flight', () => {
    assert.equal(canSend('idle', false), true);
  });

  test('blocks sending while a POST is in flight, even when idle', () => {
    assert.equal(canSend('idle', true), false);
  });

  test('blocks sending while busy or waiting for approval', () => {
    assert.equal(canSend('busy', false), false);
    assert.equal(canSend('waiting_approval', false), false);
  });

  test('blocks sending when stopped or still starting', () => {
    assert.equal(canSend('stopped', false), false);
    assert.equal(canSend('starting', false), false);
  });

  test('blocks sending before any lead state is known', () => {
    assert.equal(canSend('', false), false);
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

describe('event labels', () => {
  const labels = { 'chat.event.line_too_large': 'Lead đã dừng.' };

  test('maps a known event code to its label', () => {
    assert.equal(eventLabel(labels, 'line_too_large'), 'Lead đã dừng.');
  });

  test('keeps free text that has no label', () => {
    assert.equal(eventLabel(labels, 'turn complete'), 'turn complete');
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

describe('permission truncation flags', () => {
  test('an orphan decision row carries a false truncated flag', () => {
    const state = reduceEvents([ev(1, 'permission_decided', { requestId: 'late', decision: 'allow' })]);
    assert.equal(state.rows[0].detailTruncated, false);
  });
});

describe('parseSuccessBody', () => {
  test('resolves to null for an empty 2xx body', () => {
    assert.equal(chat.parseSuccessBody('', 'application/json'), null);
    assert.equal(chat.parseSuccessBody('', null), null);
  });

  test('ignores the body when the content type is not JSON', () => {
    assert.equal(chat.parseSuccessBody('<html>ok</html>', 'text/html; charset=utf-8'), null);
    assert.equal(chat.parseSuccessBody('ok', null), null);
  });

  test('parses a JSON body, including one with a charset parameter', () => {
    assert.deepEqual(chat.parseSuccessBody('{"id":"lead-1"}', 'application/json'), { id: 'lead-1' });
    assert.deepEqual(chat.parseSuccessBody('{"id":"lead-2"}', 'application/json; charset=utf-8'), { id: 'lead-2' });
  });

  test('rejects a malformed JSON body when the content type says JSON', () => {
    assert.throws(() => chat.parseSuccessBody('{"id":', 'application/json'), SyntaxError);
  });
});

describe('B11 live sidebar state and context refresh', () => {
  test('syncSidebarLead updates matching lead dot, data-state and thread meta', () => {
    const dot = { className: 'chat-dot is-starting' };
    const meta = { textContent: 'proj · Starting · 01.01.2026' };
    const attrs = { 'data-lead-id': 'lead-1', 'data-state': 'starting', 'data-project': 'proj', 'data-time': '01.01.2026' };
    const item = {
      getAttribute: (name) => attrs[name] ?? null,
      setAttribute: (name, value) => { attrs[name] = value; },
      querySelector: (sel) => (sel === '.chat-dot' ? dot : sel === '.chat-thread-meta' ? meta : null),
    };
    const doc = { querySelectorAll: () => [item] };

    const updated = chat.syncSidebarLead(doc, 'lead-1', 'idle', 'Idle');

    assert.equal(updated, true);
    assert.equal(dot.className, 'chat-dot is-idle');
    assert.equal(attrs['data-state'], 'idle');
    assert.equal(meta.textContent, 'proj · Idle · 01.01.2026');
  });

  test('shouldRefreshContext triggers on permission decision and turn completion', () => {
    assert.equal(chat.shouldRefreshContext({ kind: 'permission_decided' }, 'waiting_approval'), true);
    assert.equal(chat.shouldRefreshContext({ kind: 'status', text: 'turn_complete' }, 'busy'), true);
    assert.equal(chat.shouldRefreshContext({ kind: 'status', text: 'turn complete' }, 'busy'), true);
    assert.equal(chat.shouldRefreshContext({ kind: 'assistant', state: 'idle' }, 'busy'), true);
    assert.equal(chat.shouldRefreshContext({ kind: 'assistant_delta', state: 'busy' }, 'busy'), false);
  });

  test('replaceContext swaps only chat-context children and preserves details open state', () => {
    const currentDoc = createDocument();
    const details = el(currentDoc, 'DETAILS', { 'data-details-key': 'audit', open: '' }, ['old']);
    const region = el(currentDoc, 'DIV', { id: 'chat-context' }, [details]);
    currentDoc.body.appendChild(region);
    const nextDoc = createDocument();
    nextDoc.body.appendChild(el(nextDoc, 'DIV', { id: 'chat-context' }, [el(nextDoc, 'DETAILS', { 'data-details-key': 'audit' }, ['new']), 'sub-1']));

    const ok = chat.replaceContext(currentDoc, nextDoc);

    assert.equal(ok, true);
    assert.equal(region.childNodes[0], details);
    assert.equal(details.hasAttribute('open'), true);
    assert.equal(details.textContent, 'new');
    assert.equal(region.childNodes.length, 2);
  });

  test('eventLabel translates ready, turn_complete, legacy turn complete, and preserves unknown text', () => {
    const labels = { 'chat.event.ready': 'Sẵn sàng', 'chat.event.turn_complete': 'Hoàn tất lượt' };
    assert.equal(chat.eventLabel(labels, 'ready'), 'Sẵn sàng');
    assert.equal(chat.eventLabel(labels, 'turn_complete'), 'Hoàn tất lượt');
    assert.equal(chat.eventLabel(labels, 'turn complete'), 'Hoàn tất lượt');
    assert.equal(chat.eventLabel(labels, 'custom note'), 'custom note');
  });
});

function keyed(key, open) {
  return { open, getAttribute: (name) => (name === 'data-details-key' ? key : null), id: '' };
}

describe('request gate and keyed details', () => {
  test('a refresh never overlaps another and one queued event triggers exactly one more run', async () => {
    let runs = 0;
    let finish = null;
    const run = chat.createRequestGate(() => new Promise((resolve) => { runs += 1; finish = resolve; }));

    const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

    run();
    run();
    run();
    await tick();
    assert.equal(runs, 1);

    finish();
    await tick();
    assert.equal(runs, 2);

    finish();
    await tick();
    assert.equal(runs, 2);
  });

  test('formatStarted returns an empty string for a missing time', () => {
    assert.equal(chat.formatStarted(null, 'en'), '');
    assert.equal(chat.formatStarted('', 'vi'), '');
  });
});

describe('live lead chips', () => {
  function fakeChip(id, classes = [], project = 'demo', state = 'idle') {
    const dot = { className: 'chat-dot is-idle' };
    const meta = { textContent: `${project} · idle · 24/12/2026 22:54` };
    const title = { textContent: project, attrs: {}, setAttribute(name, value) { this.attrs[name] = value; } };
    const chip = {
      attrs: { 'data-lead-id': id, 'data-project': project, 'data-time': '24/12/2026 22:54', 'data-state': state, 'data-search': project },
      title,
      setAttribute(name, value) { this.attrs[name] = value; },
      meta,
      classes: new Set(classes),
      dot,
      meta,
      state,
      classList: { contains: (name) => chip.classes.has(name) },
      getAttribute: (name) => chip.attrs[name] ?? null,
      querySelector: (sel) => {
        if (sel === '.chat-dot') return dot;
        if (sel === '.chat-thread-meta') return meta;
        if (sel === '.chat-thread-title') return title;
        return null;
      },
      contains: (node) => node === chip,
      remove: () => {},
      project,
    };
    return chip;
  }

  function fakeDoc(chips, activeElement = null) {
    const bar = {
      children: chips,
      querySelectorAll: (sel) => (sel.includes('chat-empty') ? [] : bar.children.slice()),
      prepend: (...nodes) => {
        bar.children = bar.children.filter((child) => !nodes.includes(child));
        bar.children.unshift(...nodes);
      },
      insertBefore: (node, ref) => {
        bar.children = bar.children.filter((child) => child !== node);
        bar.children.splice(bar.children.indexOf(ref), 0, node);
      },
    };
    chips.forEach((chip) => {
      chip.parentNode = bar;
      chip.remove = () => { bar.children = bar.children.filter((other) => other !== chip); };
    });
    const doc = {
      activeElement,
      documentElement: { lang: 'en' },
      querySelector: (sel) => (sel === '.chat-thread-list[data-group="leads"]' ? bar : null),
      createElement: () => {
        const node = { className: '', attrs: {}, children: [], textContent: '' };
        node.setAttribute = (name, value) => { node.attrs[name] = value; };
        node.append = (...nodes) => { node.children.push(...nodes); };
        return node;
      },
    };
    return { doc, bar };
  }

  test('updates the dot of an existing chip to the new state', () => {
    const chip = fakeChip('lead-1');
    const { doc } = fakeDoc([chip]);

    assert.equal(chat.syncLeadChips(doc, [{ id: 'lead-1', project: 'demo', state: 'waiting_approval' }]), true);

    assert.equal(chip.dot.className, 'chat-dot is-waiting');
  });

  test('refreshes the state text of an existing chip and keeps its project and start time', () => {
    const chip = fakeChip('lead-1');
    const { doc } = fakeDoc([chip]);

    chat.syncLeadChips(doc, [{ id: 'lead-1', project: 'demo', state: 'stopped' }], { 'chat.state.stopped': 'Đã dừng' });

    assert.equal(chip.meta.textContent, 'demo · Đã dừng · 24/12/2026 22:54');
  });

  test('moves a lead that now waits for approval to the top of the list', () => {
    const idle = fakeChip('lead-idle');
    const other = fakeChip('lead-other');
    const { doc, bar } = fakeDoc([idle, other]);

    chat.syncLeadChips(doc, [
      { id: 'lead-idle', project: 'demo', state: 'idle' },
      { id: 'lead-other', project: 'demo', state: 'waiting_approval' },
    ]);

    assert.deepEqual(bar.children.map((chip) => chip.attrs['data-lead-id']), ['lead-other', 'lead-idle']);
  });

  test('replaces the first-message title and its search text once the lead has one', () => {
    const chip = fakeChip('lead-1', [], 'projects');
    const { doc } = fakeDoc([chip]);

    chat.syncLeadChips(doc, [{ id: 'lead-1', project: 'projects', state: 'busy', title: 'Review QES-142' }]);

    assert.equal(chip.title.textContent, 'Review QES-142');
    assert.equal(chip.title.attrs.title, 'Review QES-142');
    assert.equal(chip.attrs['data-search'], 'review qes-142 projects');
  });

  test('replaceKeepingDetails keeps the details the user opened open after the refresh', () => {
    const currentDoc = createDocument();
    const audit = el(currentDoc, 'DETAILS', { 'data-details-key': 'audit', open: '' }, ['a']);
    const more = el(currentDoc, 'DETAILS', { 'data-details-key': 'more-leads' }, ['m']);
    const current = el(currentDoc, 'DIV', {}, [audit, more]);
    const nextDoc = createDocument();
    const next = el(nextDoc, 'DIV', {}, [
      el(nextDoc, 'DETAILS', { 'data-details-key': 'more-leads' }, ['m']),
      el(nextDoc, 'DETAILS', { 'data-details-key': 'audit' }, ['a']),
    ]);

    chat.replaceKeepingDetails(current, next);

    assert.deepEqual(current.childNodes.map((node) => node.getAttribute('data-details-key')), ['more-leads', 'audit']);
    assert.equal(current.childNodes[1], audit);
    assert.equal(audit.hasAttribute('open'), true);
    assert.equal(more.hasAttribute('open'), false);
  });

  test('keeps two waiting leads in order over repeated events without moving them again', () => {
    const idle = fakeChip('lead-idle', [], 'demo', 'idle');
    const first = fakeChip('lead-w1', [], 'demo', 'waiting_approval');
    const second = fakeChip('lead-w2', [], 'demo', 'waiting_approval');
    const { doc, bar } = fakeDoc([idle, first, second]);
    let moves = 0;
    const insert = bar.insertBefore;
    bar.insertBefore = (node, ref) => { moves += 1; insert(node, ref); };
    const leads = [
      { id: 'lead-idle', project: 'demo', state: 'idle' },
      { id: 'lead-w1', project: 'demo', state: 'waiting_approval' },
      { id: 'lead-w2', project: 'demo', state: 'waiting_approval' },
    ];

    chat.syncLeadChips(doc, leads);
    const afterFirst = bar.children.map((chip) => chip.attrs['data-lead-id']);
    const movesAfterFirst = moves;
    chat.syncLeadChips(doc, leads);

    assert.deepEqual(afterFirst, ['lead-w1', 'lead-w2', 'lead-idle']);
    assert.deepEqual(bar.children.map((chip) => chip.attrs['data-lead-id']), afterFirst);
    assert.equal(moves, movesAfterFirst);
  });

  test('removes a chip whose lead is gone unless it is selected or focused', () => {
    const selected = fakeChip('lead-sel', ['is-selected']);
    const focused = fakeChip('lead-focus');
    const gone = fakeChip('lead-gone');
    const { doc, bar } = fakeDoc([selected, focused, gone], focused);

    chat.syncLeadChips(doc, []);

    assert.deepEqual(bar.children, [selected, focused]);
  });

  test('prepends a chip for a new lead built with DOM calls', () => {
    const { doc, bar } = fakeDoc([fakeChip('lead-1')]);

    chat.syncLeadChips(doc, [
      { id: 'lead-2', project: 'other', state: 'busy' },
      { id: 'lead-1', project: 'demo', state: 'idle' },
    ]);

    const [added] = bar.children;
    assert.equal(bar.children.length, 2);
    assert.equal(added.attrs['data-lead-id'], 'lead-2');
    assert.equal(added.attrs.href, '/chat?lead=lead-2');
    assert.equal(added.children[0].children[0].className, 'chat-dot is-busy');
    assert.equal(added.children[1].textContent, 'other · busy');
  });

  test('does nothing on a page without a chip bar', () => {
    const doc = { querySelector: () => null };

    assert.equal(chat.syncLeadChips(doc, [{ id: 'lead-1', state: 'idle' }]), false);
  });
});

describe('AskUserQuestion answers', () => {
  test('toggleOption replaces the choice for single select and adds or removes it for multi select', () => {
    assert.deepEqual(chat.toggleOption([0], 1, false), [1]);
    assert.deepEqual(chat.toggleOption([1], 1, false), []);
    assert.deepEqual(chat.toggleOption([0], 2, true), [0, 2]);
    assert.deepEqual(chat.toggleOption([0, 2], 0, true), [2]);
  });

  test('updateAnswers changes only the question that was touched', () => {
    const states = [{ selected: [], text: '' }, { selected: [], text: '' }];

    const next = chat.updateAnswers(states, 1, { pick: 1, multi: true });

    assert.deepEqual(next[0], { selected: [], text: '' });
    assert.deepEqual(next[1], { selected: [1], text: '' });
    assert.deepEqual(states[1], { selected: [], text: '' });
  });

  test('answersReady needs a choice or text for every question', () => {
    assert.equal(chat.answersReady([{ selected: [0], text: '' }, { selected: [], text: '  ' }]), false);
    assert.equal(chat.answersReady([{ selected: [0], text: '' }, { selected: [], text: 'later' }]), true);
  });

  test('questionDecisionBody sends option indexes and trimmed text, never labels', () => {
    const states = [{ selected: [2, 0], text: ' staging ' }, { selected: [], text: 'free' }];

    assert.deepEqual(chat.questionDecisionBody(states), {
      decision: 'answer',
      answers: [{ selected: [0, 2], text: 'staging' }, { selected: [], text: 'free' }],
    });
  });

  test('radioTarget moves with arrows and wraps around', () => {
    assert.equal(chat.radioTarget('ArrowDown', 0, 3), 1);
    assert.equal(chat.radioTarget('ArrowRight', 2, 3), 0);
    assert.equal(chat.radioTarget('ArrowUp', 0, 3), 2);
    assert.equal(chat.radioTarget('Enter', 0, 3), null);
  });

  test('a permission event carries its questions into the row', () => {
    const questions = [{ question: 'Deploy?', options: [{ label: 'Yes' }, { label: 'No' }], multiSelect: false }];
    const state = reduceEvents([ev(1, 'permission', { requestId: 'r1', toolName: 'AskUserQuestion', questions })]);

    assert.equal(state.rows[0].questions.length, 1);
    assert.equal(state.rows[0].questions[0].question, 'Deploy?');
    assert.equal(state.rows[0].questions[0].options.length, 2);
  });

  test('a permission event without questions has an empty question list', () => {
    const state = reduceEvents([ev(1, 'permission', { requestId: 'r1', toolName: 'Bash', summary: 'ls' })]);

    assert.deepEqual(state.rows[0].questions, []);
  });
});

describe('bindStart', () => {
  const flush = () => new Promise((resolve) => setImmediate(resolve));

  function startFixture() {
    const handlers = {};
    const submit = {
      disabled: false,
      attrs: {},
      setAttribute(name, value) { this.attrs[name] = String(value); },
      removeAttribute(name) { delete this.attrs[name]; },
    };
    const banner = { textContent: '', hidden: true };
    const form = {
      elements: { project: { value: 'proj' }, model: { value: 'opus' } },
      getAttribute: () => '/api/leads',
      addEventListener: (type, fn) => { handlers[type] = fn; },
      querySelector: () => submit,
    };
    const elements = { 'chat-start': form, 'chat-start-error': banner };
    const win = { location: { assigned: '', assign(href) { this.assigned = href; } } };
    const doc = { getElementById: (id) => elements[id] ?? null };
    return { doc, win, submit, banner, submitForm: () => handlers.submit({ preventDefault() {} }) };
  }

  function stubFetch(t, respond) {
    const calls = [];
    const original = globalThis.fetch;
    globalThis.fetch = async (url, init) => { calls.push({ url, init }); return respond(); };
    t.after(() => { globalThis.fetch = original; });
    return calls;
  }

  const created = () => ({
    ok: true,
    text: async () => '{"id":"lead-1"}',
    headers: { get: () => 'application/json' },
  });

  test('a double submit starts one lead and marks the button busy while in flight', async (t) => {
    const calls = stubFetch(t, created);
    const fixture = startFixture();
    chat.bindStart(fixture.doc, fixture.win, {});

    fixture.submitForm();
    fixture.submitForm();
    await flush();

    assert.equal(calls.length, 1);
    assert.equal(fixture.submit.disabled, true);
    assert.equal(fixture.submit.attrs['aria-busy'], 'true');
    assert.equal(fixture.win.location.assigned, '/chat?lead=lead-1');
  });

  test('re-enables the button after a failed start so the user can retry', async (t) => {
    const calls = stubFetch(t, async () => { throw new TypeError('offline'); });
    const fixture = startFixture();
    chat.bindStart(fixture.doc, fixture.win, {});

    fixture.submitForm();
    await flush();

    assert.equal(fixture.submit.disabled, false);
    assert.equal(fixture.submit.attrs['aria-busy'], undefined);
    assert.equal(fixture.banner.hidden, false);

    fixture.submitForm();
    await flush();
    assert.equal(calls.length, 2);
  });
});

describe('bindStream end of stream', () => {
  function streamFixture(t) {
    const created = [];
    const original = globalThis.EventSource;
    globalThis.EventSource = class {
      constructor(url) {
        this.url = url;
        this.readyState = 1;
        this.listeners = {};
        this.closed = 0;
        created.push(this);
      }
      addEventListener(type, fn) { this.listeners[type] = fn; }
      close() { this.closed += 1; this.readyState = 2; }
    };
    t.after(() => { globalThis.EventSource = original; });
    const dispatched = [];
    const ctx = {
      leadState: 'busy',
      banner: { textContent: '', hidden: true },
      dispatch: (payload) => { dispatched.push(payload); ctx.leadState = payload.state ?? ctx.leadState; },
      setState: (state) => { ctx.leadState = state; },
    };
    chat.bindStream({ streamUrl: '/s', labels: {} }, ctx);
    return { stream: created[0], ctx, dispatched };
  }

  test('a stopped chat event with more events to come keeps the stream open', (t) => {
    const { stream, dispatched } = streamFixture(t);

    stream.listeners.chat({ data: JSON.stringify({ seq: 1, kind: 'permission_decided', state: 'stopped' }) });

    assert.equal(dispatched.length, 1);
    assert.equal(stream.closed, 0);
  });

  test('an end event closes the stream', (t) => {
    const { stream } = streamFixture(t);

    stream.listeners.chat({ data: JSON.stringify({ seq: 1, kind: 'status', state: 'stopped' }) });
    stream.listeners.end({ data: '{}' });

    assert.equal(stream.closed, 1);
  });

  test('an idle lead keeps its stream open', (t) => {
    const { stream } = streamFixture(t);

    stream.listeners.chat({ data: JSON.stringify({ seq: 2, kind: 'status', state: 'idle' }) });

    assert.equal(stream.closed, 0);
  });
});


describe('date format shared with the server', () => {
  const fixture = JSON.parse(readFileSync(new URL('../fixtures/date_format.json', import.meta.url), 'utf8'));
  test('formatStarted matches the server format for vi and en on ten dates', () => {
    assert.equal(fixture.length, 10);
    for (const row of fixture) {
      assert.equal(chat.formatStarted(row.at, 'vi'), row.vi, `vi ${row.at}`);
      assert.equal(chat.formatStarted(row.at, 'en'), row.en, `en ${row.at}`);
    }
  });
});

describe('bindStream while the tab is hidden', () => {
  test('a hidden tab closes its lead stream and reopens after the last sequence when shown', (t) => {
    const created = [];
    const originalEventSource = globalThis.EventSource;
    const originalSetTimeout = globalThis.setTimeout;
    const originalClearTimeout = globalThis.clearTimeout;
    const timers = new Map();
    let nextId = 1;
    globalThis.EventSource = class {
      constructor(url) {
        this.url = url;
        this.readyState = 1;
        this.listeners = {};
        this.closed = 0;
        created.push(this);
      }
      addEventListener(type, fn) { this.listeners[type] = fn; }
      close() { this.closed += 1; this.readyState = 2; }
    };
    globalThis.setTimeout = (fn) => { const id = nextId++; timers.set(id, fn); return id; };
    globalThis.clearTimeout = (id) => timers.delete(id);
    t.after(() => {
      globalThis.EventSource = originalEventSource;
      globalThis.setTimeout = originalSetTimeout;
      globalThis.clearTimeout = originalClearTimeout;
    });
    const listeners = [];
    const doc = {
      hidden: false,
      addEventListener: (type, fn) => listeners.push(fn),
      removeEventListener: () => {},
    };
    const setVisibility = (hidden) => { doc.hidden = hidden; for (const fn of listeners) fn(); };
    const ctx = {
      doc,
      leadState: 'busy',
      banner: { textContent: '', hidden: true },
      dispatch: () => {},
      setState: () => {},
    };

    chat.bindStream({ streamUrl: '/s', messagesUrl: '/m', labels: {} }, ctx);
    created[0].listeners.chat({ data: JSON.stringify({ seq: 3, kind: 'assistant_delta', text: 'x' }) });
    setVisibility(true);
    for (const [id, fn] of [...timers]) { timers.delete(id); fn(); }
    setVisibility(false);

    assert.equal(created[0].closed >= 1, true);
    assert.equal(created.length, 2);
    assert.equal(created[1].url, '/s?after=3');
    assert.equal(ctx.banner.hidden, true);
  });
});

describe('focus after a redraw that replaced the focused card', () => {
  test('moves focus to the message box when it is free', () => {
    const input = { disabled: false, focused: false, focus() { this.focused = true; } };
    const log = { focused: false, focus() { this.focused = true; } };
    chat.focusAfterRedraw({ getElementById: (id) => (id === 'chat-input' ? input : null) }, log);
    assert.equal(input.focused, true);
    assert.equal(log.focused, false);
  });

  test('moves focus to the conversation log, never to the body, when the message box is busy', () => {
    const input = { disabled: true, focused: false, focus() { this.focused = true; } };
    const log = { focused: false, tabIndex: undefined, focus() { this.focused = true; } };
    chat.focusAfterRedraw({ getElementById: (id) => (id === 'chat-input' ? input : null) }, log);
    assert.equal(input.focused, false);
    assert.equal(log.focused, true);
    assert.equal(log.tabIndex, -1);
  });
});

function streamHarness(t, { hidden = false } = {}) {
  const originalEventSource = globalThis.EventSource;
  const originalSetTimeout = globalThis.setTimeout;
  const originalClearTimeout = globalThis.clearTimeout;
  const timers = new Map();
  let nextId = 1;
  const created = [];
  globalThis.EventSource = class {
    constructor(url) { this.url = url; this.listeners = {}; this.readyState = 1; this.closed = 0; created.push(this); }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() { this.closed += 1; this.readyState = 2; }
  };
  globalThis.setTimeout = (fn) => { const id = nextId++; timers.set(id, fn); return id; };
  globalThis.clearTimeout = (id) => timers.delete(id);
  t.after(() => {
    globalThis.EventSource = originalEventSource;
    globalThis.setTimeout = originalSetTimeout;
    globalThis.clearTimeout = originalClearTimeout;
  });
  const visibility = new Set();
  const log = { children: [], appendChild(node) { this.children.push(node); } };
  const doc = {
    hidden,
    getElementById: (id) => (id === 'chat-log' ? log : null),
    createElement: () => ({ className: '', textContent: '' }),
    addEventListener: (type, fn) => { if (type === 'visibilitychange') visibility.add(fn); },
    removeEventListener: (type, fn) => visibility.delete(fn),
  };
  const dispatched = [];
  const banner = { textContent: '', hidden: true };
  const ctx = { doc, banner, dispatch: (payload) => dispatched.push(payload), setState: () => {} };
  chat.bindStream({ streamUrl: '/s', messagesUrl: '/m', labels: { 'chat.replay.cut': 'CUT', 'chat.replay.gap': 'GAP' } }, ctx);
  return {
    created,
    log,
    dispatched,
    banner,
    current: () => created[created.length - 1],
    setHidden(value) {
      doc.hidden = value;
      for (const fn of [...visibility]) fn();
    },
    runTimers() {
      for (const [id, fn] of [...timers]) {
        timers.delete(id);
        fn();
      }
    },
  };
}

function sendInfo(stream, missed) {
  stream.listeners.info({ data: JSON.stringify({ missed, state: 'busy' }) });
}

function sendChat(stream, seq) {
  stream.listeners.chat({ data: JSON.stringify({ seq, kind: 'assistant_delta', text: 'x' }) });
}

describe('bindStream marks a cut replay only when events were lost', () => {
  test('a first replay that lost events shows one muted line', (t) => {
    const h = streamHarness(t);
    sendInfo(h.current(), true);
    sendChat(h.current(), 1001);
    assert.equal(h.log.children.length, 1);
    assert.equal(h.log.children[0].className, 'chat-note');
    assert.equal(h.log.children[0].textContent, 'CUT');
  });

  test('a first replay that starts at the first event shows no line', (t) => {
    const h = streamHarness(t);
    sendInfo(h.current(), false);
    sendChat(h.current(), 1);
    assert.equal(h.log.children.length, 0);
  });

  test('a first replay with a sequence jump but no lost events shows no line', (t) => {
    const h = streamHarness(t);
    sendInfo(h.current(), false);
    sendChat(h.current(), 7);
    assert.equal(h.log.children.length, 0);
  });
});

describe('bindStream resumes after the tab was hidden', () => {
  test('a tab opened in the background opens its stream only when shown', (t) => {
    const h = streamHarness(t, { hidden: true });
    h.runTimers();
    assert.equal(h.created.length, 0);
    h.setHidden(false);
    assert.equal(h.created.length, 1);
  });

  test('a resume that lost events shows the cut line once, at the resumed point', (t) => {
    const h = streamHarness(t);
    sendInfo(h.current(), false);
    sendChat(h.current(), 1);
    sendChat(h.current(), 2);
    sendChat(h.current(), 3);
    h.setHidden(true);
    h.runTimers();
    h.setHidden(false);

    assert.equal(h.created.length, 2);
    assert.equal(h.created[1].url, '/s?after=3');
    sendInfo(h.current(), true);
    sendChat(h.current(), 1004);
    sendChat(h.current(), 1005);
    assert.equal(h.log.children.length, 1);
    assert.equal(h.log.children[0].className, 'chat-note');
    assert.equal(h.log.children[0].textContent, 'GAP');
  });

  test('a resume without lost events shows no cut line, even when the sequence jumps', (t) => {
    const h = streamHarness(t);
    sendInfo(h.current(), false);
    sendChat(h.current(), 3);
    h.setHidden(true);
    h.runTimers();
    h.setHidden(false);

    sendInfo(h.current(), false);
    sendChat(h.current(), 9);
    assert.equal(h.log.children.length, 0);
  });

  test('a stream that closed for good reconnects when the tab is shown again', (t) => {
    const h = streamHarness(t);
    sendInfo(h.current(), false);
    sendChat(h.current(), 3);
    h.current().readyState = 2;
    h.current().listeners.error();
    assert.equal(h.banner.hidden, false);

    h.setHidden(false);

    assert.equal(h.created.length, 2);
    assert.equal(h.created[1].url, '/s?after=3');
    sendInfo(h.current(), false);
    assert.equal(h.banner.hidden, true);
  });

  test('a finished lead does not reconnect when the tab is shown again', (t) => {
    const h = streamHarness(t);
    h.current().listeners.end({ data: '{}' });

    h.setHidden(false);

    assert.equal(h.created.length, 1);
  });
});

describe('focus when the question card is redrawn', () => {
  const questionRow = {
    key: 'perm-1',
    kind: 'permission',
    requestId: 'req-1',
    toolName: 'AskUserQuestion',
    summary: '',
    detail: '',
    detailTruncated: false,
    decision: null,
    questions: [{ question: 'Which branch?', header: 'Branch', options: [{ label: 'main' }], multiSelect: false }],
  };

  class StubNode {
    constructor(doc, tagName) {
      this.doc = doc;
      this.tagName = tagName;
      this.childNodes = [];
      this.parentNode = null;
      this.className = '';
      this.textContent = '';
      this.disabled = false;
      this.hidden = false;
      this.open = false;
      this.listeners = {};
      this.classList = { add() {}, remove() {}, toggle() {}, contains: () => false };
    }

    appendChild(node) {
      node.parentNode = this;
      this.childNodes.push(node);
      return node;
    }

    append(...nodes) {
      nodes.forEach((node) => this.appendChild(node));
    }

    replaceWith(node) {
      const siblings = this.parentNode.childNodes;
      siblings[siblings.indexOf(this)] = node;
      node.parentNode = this.parentNode;
      this.parentNode = null;
    }

    contains(node) {
      for (let current = node; current; current = current.parentNode) {
        if (current === this) return true;
      }
      return false;
    }

    addEventListener(type, fn) {
      this.listeners[type] = fn;
    }

    setAttribute(name, value) {
      this[name] = value;
    }

    focus() {
      this.doc.activeElement = this;
    }
  }

  function stubDocument() {
    const doc = {
      activeElement: null,
      createElement: (tag) => new StubNode(doc, tag),
      getElementById: (id) => (id === 'chat-input' ? doc.input : null),
    };
    doc.body = new StubNode(doc, 'BODY');
    return doc;
  }

  function findWithClass(node, className) {
    if (String(node.className ?? '').split(' ').includes(className)) return node;
    for (const child of node.childNodes) {
      const found = findWithClass(child, className);
      if (found) return found;
    }
    return null;
  }

  function questionFixture(t, inputDisabled) {
    const doc = stubDocument();
    const previous = globalThis.document;
    globalThis.document = doc;
    t.after(() => { globalThis.document = previous; });
    const log = doc.createElement('div');
    doc.input = doc.createElement('textarea');
    doc.input.disabled = inputDisabled;
    doc.body.append(log, doc.input);
    const ctx = { doc, labels: {}, answer() {}, decide() {} };
    const render = chat.createLogRenderer(log, ctx);
    render([questionRow]);
    doc.activeElement = findWithClass(log, 'chat-question-answer');
    assert.ok(doc.activeElement, 'answer button is rendered');
    return { doc, log, render };
  }

  test('moves focus to the message box after the card is replaced when the box is free', (t) => {
    const { doc, render } = questionFixture(t, false);
    render([{ ...questionRow }]);
    assert.equal(doc.activeElement, doc.input);
  });

  test('moves focus to the log, never to the body, when the message box is busy', (t) => {
    const { doc, log, render } = questionFixture(t, true);
    render([{ ...questionRow }]);
    assert.equal(doc.activeElement, log);
    assert.equal(log.tabIndex, -1);
  });
});
