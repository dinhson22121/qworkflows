(function (root) {
  const MAX_MESSAGE_RUNES = 8000;
  const NEAR_BOTTOM_PX = 48;
  const COMPOSER_MAX_PX = 140;
  const IME_KEY_CODE = 229;
  const CHUNK_CHARS = 4000;
  const DETAIL_PREVIEW_CHARS = 600;
  const DETAIL_PREVIEW_LINES = 12;
  const EVENT_CHAT = 'chat';
  const EVENT_INFO = 'info';
  const EVENT_END = 'end';
  const EVENT_SOURCE_CLOSED = 2;
  const STOPPED_STATE = 'stopped';
  const JSON_MEDIA_TYPE = /^application\/json\s*(;|$)/i;
  const DECISION_PREFIX = 'chat.decision.';
  const STATE_PREFIX = 'chat.state.';
  const patch = root.QWPatch ?? (typeof require === 'function' ? require('./patch.js') : null);
  const QWSession = root.QWSession ?? (typeof require === 'function' ? require('./session.js') : null);
  const ERROR_PREFIX = 'chat.error.';
  const EVENT_LABEL_PREFIX = 'chat.event.';
  const KEY_ERROR_GENERIC = 'chat.error.generic';
  const KEY_REPLAY_CUT = 'chat.replay.cut';
  const KEY_REPLAY_GAP = 'chat.replay.gap';
  const KEY_ERROR_NETWORK = 'chat.error.network';
  const KEY_PERM_ARIA = 'chat.perm.aria';
  const KEY_PERM_NOTICE = 'chat.perm.notice';
  const KEY_PERM_QUESTION = 'chat.perm.question';
  const KEY_PERM_ALLOW = 'chat.perm.allow';
  const KEY_PERM_DENY = 'chat.perm.deny';
  const KEY_QUESTION_ARIA = 'chat.question.aria';
  const KEY_QUESTION_ANSWER = 'chat.question.answer';
  const KEY_QUESTION_SKIP = 'chat.question.skip';
  const KEY_QUESTION_OTHER = 'chat.question.other';
  const KEY_QUESTION_HINT = 'chat.question.placeholder';
  const KEY_QUESTION_MULTI = 'chat.question.multi';
  const KEY_QUESTION_NOTICE = 'chat.question.notice';
  const KEY_DETAIL_SHOW_FULL = 'chat.detail.show_full';
  const KEY_DETAIL_MUST_EXPAND = 'chat.detail.must_expand';
  const KEY_DETAIL_TRUNCATED = 'chat.detail.truncated_warning';
  const KEY_DETAIL_DENIED = 'chat.detail.truncated_denied';
  const KEY_STREAM_CLOSED = 'chat.stream.closed';
  const DECISION_ALLOW = 'allow';
  const DECISION_DENY = 'deny';
  const DECISION_ANSWER = 'answer';
  const STATE_IDLE = 'idle';
  const STREAM_KINDS = new Set(['assistant_delta', 'assistant']);
  const LEADS_EVENT = 'qw:leads';
  const LEADS_URL = '/api/leads';
  const LOOKUP_PRESENT = 'present';
  const LOOKUP_GONE = 'gone';
  const LOOKUP_UNKNOWN = 'unknown';
  const RETRY_MIN_MS = 1000;
  const RETRY_MAX_MS = 30000;
  const ERROR_NOT_FOUND = 'not_found';
  const ERROR_UNKNOWN_REQUEST = 'unknown_request';
  const CARD_SELECTOR = '.chat-perm';
  const PENDING_SELECTOR = '.chat-perm-deny, .chat-question-skip';
  const CHIP_BAR_SELECTOR = '.chat-thread-list[data-group="leads"]';
  const CHIP_SELECTOR = '.chat-lead[data-lead-id]';
  const CHIP_SELECTED_CLASS = 'is-selected';
  const CHAT_HREF = '/chat?lead=';
  const DRAFT_PREFIX = 'qw_draft:';
  const EMPTY_CLASS = 'chat-empty';
  const STATE_WAITING = 'waiting_approval';
  const REFRESH_TIMEOUT_MS = 10000;

  const INITIAL_STATE = Object.freeze({ rows: Object.freeze([]), lastSeq: 0 });

  function trimDraft(text) {
    return String(text ?? '').trim();
  }

  function runeLength(text) {
    return Array.from(text).length;
  }

  function canSend(state, sending) {
    return sending !== true && state === STATE_IDLE;
  }

  function validateDraft(text, max = MAX_MESSAGE_RUNES) {
    const trimmed = trimDraft(text);
    if (trimmed === '') {
      return { ok: false, reason: 'empty', text: '' };
    }
    if (runeLength(trimmed) > max) {
      return { ok: false, reason: 'too_long', text: trimmed };
    }
    return { ok: true, reason: '', text: trimmed };
  }

  function makeRow(event, fields) {
    return { key: event.seq, ...fields };
  }

  function textOf(event) {
    return String(event.text ?? '');
  }

  function appendRow(rows, row) {
    return [...rows, row];
  }

  function replaceAt(rows, index, row) {
    return rows.map((item, i) => (i === index ? row : item));
  }

  function findLastIndex(rows, predicate) {
    return rows.findLastIndex(predicate);
  }

  function isStreaming(row) {
    return row.kind === 'assistant' && row.streaming === true;
  }

  function addUser(rows, event) {
    return appendRow(rows, makeRow(event, { kind: 'user', text: textOf(event) }));
  }

  function closeStreaming(rows) {
    const index = findLastIndex(rows, isStreaming);
    if (index < 0) {
      return rows;
    }
    return replaceAt(rows, index, { ...rows[index], streaming: false });
  }

  function rowsForKind(kind, rows) {
    return STREAM_KINDS.has(kind) ? rows : closeStreaming(rows);
  }

  function appendDelta(rows, event) {
    const index = findLastIndex(rows, isStreaming);
    if (index < 0) {
      return appendRow(rows, makeRow(event, { kind: 'assistant', text: textOf(event), streaming: true }));
    }
    const row = rows[index];
    return replaceAt(rows, index, { ...row, text: row.text + textOf(event) });
  }

  function finishAssistant(rows, event) {
    const index = findLastIndex(rows, isStreaming);
    if (index < 0) {
      return appendRow(rows, makeRow(event, { kind: 'assistant', text: textOf(event), streaming: false }));
    }
    return replaceAt(rows, index, { ...rows[index], text: textOf(event), streaming: false });
  }

  function addTool(rows, event) {
    const row = {
      kind: 'tool',
      toolUseId: event.toolUseId ?? '',
      toolName: event.toolName ?? '',
      args: event.summary || event.text || '',
      result: null,
      isError: false,
    };
    return appendRow(rows, makeRow(event, row));
  }

  function attachToolResult(rows, event) {
    const toolUseId = event.toolUseId ?? '';
    const isError = event.isError === true;
    const index = findLastIndex(
      rows,
      (row) => row.kind === 'tool' && row.result === null && row.toolUseId === toolUseId
    );
    if (index < 0) {
      const orphan = { kind: 'tool', toolUseId, toolName: event.toolName ?? '', args: '', result: textOf(event), isError };
      return appendRow(rows, makeRow(event, orphan));
    }
    return replaceAt(rows, index, { ...rows[index], result: textOf(event), isError });
  }

  function findPermission(rows, requestId) {
    return findLastIndex(rows, (row) => row.kind === 'permission' && row.requestId === requestId);
  }

  function permissionFields(event) {
    return {
      toolName: event.toolName ?? '',
      summary: event.summary || event.text || '',
      detail: String(event.detail ?? ''),
      detailTruncated: event.detailTruncated === true,
      questions: Array.isArray(event.questions) ? event.questions : [],
    };
  }

  function addPermission(rows, event) {
    const requestId = event.requestId ?? '';
    if (findPermission(rows, requestId) >= 0) {
      return rows;
    }
    const row = { kind: 'permission', requestId, ...permissionFields(event), decision: null };
    return appendRow(rows, makeRow(event, row));
  }

  function decidePermission(rows, event) {
    const requestId = event.requestId ?? '';
    const decision = String(event.decision ?? '');
    const index = findPermission(rows, requestId);
    if (index < 0) {
      const orphan = {
        kind: 'permission',
        requestId,
        toolName: '',
        summary: '',
        detail: '',
        detailTruncated: false,
        questions: [],
        decision,
      };
      return appendRow(rows, makeRow(event, orphan));
    }
    return replaceAt(rows, index, { ...rows[index], decision });
  }

  function settlePending(state) {
    const rows = state.rows.map((row) => (
      row.kind === 'permission' && row.decision === null ? { ...row, decision: STOPPED_STATE } : row
    ));
    return { ...state, rows };
  }

  function addStatus(rows, event) {
    return appendRow(rows, makeRow(event, { kind: 'status', text: textOf(event) }));
  }

  function addError(rows, event) {
    return appendRow(rows, makeRow(event, { kind: 'error', text: textOf(event) }));
  }

  const HANDLERS = new Map([
    ['user', addUser],
    ['assistant_delta', appendDelta],
    ['assistant', finishAssistant],
    ['tool', addTool],
    ['tool_result', attachToolResult],
    ['permission', addPermission],
    ['permission_decided', decidePermission],
    ['status', addStatus],
    ['error', addError],
  ]);

  function applyEvent(state, event) {
    if (!event || !Number.isInteger(event.seq) || event.seq <= state.lastSeq) {
      return state;
    }
    const handler = HANDLERS.get(event.kind);
    const rows = handler ? handler(rowsForKind(event.kind, state.rows), event) : state.rows;
    return { rows, lastSeq: event.seq };
  }

  function reduceEvents(events, state = INITIAL_STATE) {
    return events.reduce(applyEvent, state);
  }

  function previewOf(detail) {
    const firstLines = String(detail ?? '').split('\n').slice(0, DETAIL_PREVIEW_LINES).join('\n');
    return Array.from(firstLines).slice(0, DETAIL_PREVIEW_CHARS).join('');
  }

  function needsExpansion(detail, truncated) {
    if (truncated === true) {
      return true;
    }
    const text = String(detail ?? '');
    return text.split('\n').length > DETAIL_PREVIEW_LINES || runeLength(text) > DETAIL_PREVIEW_CHARS;
  }

  function canAllow(detail, truncated, expanded) {
    if (truncated === true) {
      return false;
    }
    return expanded === true || !needsExpansion(detail, false);
  }

  function errorLabel(labels, code) {
    return labels[ERROR_PREFIX + code] ?? labels[KEY_ERROR_GENERIC] ?? '';
  }

  const EVENT_KIND_PERMISSION_DECIDED = 'permission_decided';
  const EVENT_KIND_STATUS = 'status';
  const STATE_BUSY = 'busy';
  const STATUS_READY = 'ready';
  const STATUS_TURN_COMPLETE = 'turn_complete';
  const LEGACY_STATUS_TURN_COMPLETE = 'turn complete';
  const CONTEXT_REGION_ID = 'chat-context';
  const AUDIT_REGION_ID = 'chat-audit';

  function normalizeStatusCode(text) {
    if (text === LEGACY_STATUS_TURN_COMPLETE) {
      return STATUS_TURN_COMPLETE;
    }
    return text;
  }

  function eventLabel(labels, text) {
    const code = normalizeStatusCode(text);
    return labels[EVENT_LABEL_PREFIX + code] ?? text;
  }

  function decisionLabel(labels, decision) {
    if (decision === STOPPED_STATE) return stateTextOf(labels, decision);
    return labels[DECISION_PREFIX + decision] ?? decision;
  }

  const STATE_DOT_CLASSES = {
    idle: 'is-idle',
    busy: 'is-busy',
    waiting_approval: 'is-waiting',
    stopped: 'is-stopped',
    starting: 'is-starting',
  };

  function stateDotClass(state) {
    return STATE_DOT_CLASSES[state] ?? 'is-unknown';
  }

  function shouldRefreshContext(event, previousLeadState) {
    if (!event) {
      return false;
    }
    if (event.kind === EVENT_KIND_PERMISSION_DECIDED) {
      return true;
    }
    if (event.kind === EVENT_KIND_STATUS && normalizeStatusCode(event.text) === STATUS_TURN_COMPLETE) {
      return true;
    }
    return previousLeadState === STATE_BUSY && event.state === STATE_IDLE;
  }

  function replaceContext(currentDoc, nextDoc) {
    const current = currentDoc.getElementById(CONTEXT_REGION_ID);
    const next = nextDoc.getElementById(CONTEXT_REGION_ID);
    if (!current || !next) {
      return false;
    }
    const changes = [
      replaceKeepingDetails(current, next),
      replaceAuditRegion(currentDoc, nextDoc),
    ];
    return changes.includes(true);
  }

  function replaceAuditRegion(currentDoc, nextDoc) {
    return replaceKeepingDetails(currentDoc.getElementById(AUDIT_REGION_ID), nextDoc.getElementById(AUDIT_REGION_ID));
  }

  function replaceKeepingDetails(current, next) {
    if (!current || !next) return false;
    return patch.patchChildren(current, next) > 0;
  }

  function createRequestGate(task) {
    let running = false;
    let queued = false;
    const run = () => {
      if (running) {
        queued = true;
        return;
      }
      running = true;
      queued = false;
      Promise.resolve()
        .then(task)
        .catch(() => {})
        .finally(() => {
          running = false;
          if (queued) run();
        });
    };
    return run;
  }

  function syncSidebarLead(doc, leadId, stateName, stateLabel) {
    if (!leadId || typeof doc.querySelectorAll !== 'function') {
      return false;
    }
    let updated = false;
    doc.querySelectorAll('.chat-lead[data-lead-id]').forEach((item) => {
      if (item.getAttribute('data-lead-id') !== leadId) {
        return;
      }
      const dot = item.querySelector('.chat-dot');
      if (dot) {
        dot.className = 'chat-dot ' + stateDotClass(stateName);
      }
      item.setAttribute('data-state', stateName);
      const meta = item.querySelector('.chat-thread-meta');
      if (meta) {
        meta.textContent = threadMeta(item.getAttribute('data-project') ?? '', stateLabel, item.getAttribute('data-time') ?? '');
      }
      updated = true;
    });
    return updated;
  }

  function formatStarted(iso, lang) {
    if (!iso) return '';
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return '';
    const pad = (n) => String(n).padStart(2, '0');
    const day = pad(date.getDate());
    const month = pad(date.getMonth() + 1);
    const year = date.getFullYear();
    const dayFirst = lang === 'vi';
    const dateText = dayFirst ? `${day}/${month}/${year}` : `${month}/${day}/${year}`;
    return `${dateText} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }

  function stateTextOf(labels, state) {
    const name = String(state ?? '');
    return labelOf(labels, STATE_PREFIX + name) || name;
  }

  function threadMeta(project, state, started) {
    return [project, state, started].filter(Boolean).join(' · ');
  }

  function leadTitleOf(lead, started) {
    return String(lead.title ?? '') || [lead.project, started].filter(Boolean).join(' · ');
  }

  function buildLeadChip(doc, lead, labels, lang) {
    const started = formatStarted(lead.startedAt, lang);
    const title = leadTitleOf(lead, started);
    const project = String(lead.project ?? '');
    const chip = doc.createElement('a');
    chip.className = 'chat-thread chat-lead';
    chip.setAttribute('data-lead-id', lead.id);
    chip.setAttribute('data-search', [title, project].join(' ').toLowerCase());
    chip.setAttribute('data-project', project);
    chip.setAttribute('data-time', started);
    chip.setAttribute('data-state', String(lead.state ?? ''));
    chip.setAttribute('href', CHAT_HREF + encodeURIComponent(lead.id));
    const top = doc.createElement('span');
    top.className = 'chat-thread-top';
    const dot = doc.createElement('span');
    dot.className = 'chat-dot ' + stateDotClass(lead.state);
    dot.setAttribute('aria-hidden', 'true');
    const name = doc.createElement('span');
    name.className = 'chat-thread-title';
    name.setAttribute('title', title);
    name.textContent = title;
    top.append(dot, name);
    const meta = doc.createElement('span');
    meta.className = 'chat-thread-meta';
    meta.textContent = threadMeta(project, stateTextOf(labels, lead.state), started);
    chip.append(top, meta);
    return chip;
  }

  function keepsChip(doc, chip) {
    return chip.classList.contains(CHIP_SELECTED_CLASS) || chip.contains(doc.activeElement);
  }

  function refreshTitle(chip, lead) {
    const title = String(lead.title ?? '');
    const node = chip.querySelector('.chat-thread-title');
    if (title === '' || !node || node.textContent === title) return;
    const project = chip.getAttribute('data-project') ?? '';
    node.textContent = title;
    node.setAttribute('title', title);
    chip.setAttribute('data-search', [title, project].join(' ').toLowerCase());
  }

  function moveWaitingAboveIdle(chip) {
    const parent = chip.parentNode;
    if (!parent || typeof parent.querySelectorAll !== 'function') return;
    const chips = Array.from(parent.querySelectorAll(CHIP_SELECTOR));
    const firstIdle = chips.find((node) => node !== chip && node.getAttribute('data-state') !== STATE_WAITING);
    if (!firstIdle || chips.indexOf(firstIdle) > chips.indexOf(chip)) return;
    parent.insertBefore(chip, firstIdle);
  }

  function refreshExistingChip(chip, lead, labels) {
    chip.setAttribute('data-state', String(lead.state ?? ''));
    const dot = chip.querySelector('.chat-dot');
    if (dot) {
      dot.className = 'chat-dot ' + stateDotClass(lead.state);
    }
    const meta = chip.querySelector('.chat-thread-meta');
    if (meta) {
      const project = chip.getAttribute('data-project') ?? '';
      const started = chip.getAttribute('data-time') ?? '';
      meta.textContent = threadMeta(project, stateTextOf(labels, lead.state), started);
    }
    refreshTitle(chip, lead);
    if (lead.state === STATE_WAITING) {
      moveWaitingAboveIdle(chip);
    }
  }

  function syncLeadChips(doc, leads, labels = {}) {
    const bar = doc.querySelector(CHIP_BAR_SELECTOR);
    if (!bar || !Array.isArray(leads)) {
      return false;
    }
    const lang = doc.documentElement?.lang ?? '';
    const incoming = new Map(leads.filter((lead) => lead && lead.id).map((lead) => [lead.id, lead]));
    bar.querySelectorAll(CHIP_SELECTOR).forEach((chip) => {
      const lead = incoming.get(chip.getAttribute('data-lead-id'));
      if (!lead) {
        if (!keepsChip(doc, chip)) chip.remove();
        return;
      }
      incoming.delete(lead.id);
      refreshExistingChip(chip, lead, labels);
    });
    if (incoming.size > 0) {
      bar.querySelectorAll(':scope > .' + EMPTY_CLASS).forEach((node) => node.remove());
    }
    const fresh = Array.from(incoming.values());
    const build = (lead) => buildLeadChip(doc, lead, labels, lang);
    const waiting = fresh.filter((lead) => lead.state === STATE_WAITING).map(build);
    const others = fresh.filter((lead) => lead.state !== STATE_WAITING).map(build);
    bar.prepend(...waiting, ...others);
    return true;
  }

  const api = {
    MAX_MESSAGE_RUNES,
    INITIAL_STATE,
    trimDraft,
    runeLength,
    validateDraft,
    canSend,
    applyEvent,
    reduceEvents,
    errorLabel,
    eventLabel,
    decisionLabel,
    previewOf,
    needsExpansion,
    canAllow,
    parseSuccessBody,
    stateDotClass,
    shouldRefreshContext,
    replaceContext,
    syncSidebarLead,
    bindStart,
    bindStream,
    syncLeadChips,
    replaceKeepingDetails,
    toggleOption,
    radioTarget,
    answersReady,
    questionDecisionBody,
    updateAnswers,
    createRequestGate,
    focusAfterRedraw,
    createLogRenderer,
    submitDecision,
    settlePending,
    bindCompose,
    bindLead,
    refreshContext,
    REFRESH_TIMEOUT_MS,
    buildLeadChip,
    refreshExistingChip,
    formatStarted,
  };
  root.QWChat = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    boot(document, root);
  }

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined) {
      node.textContent = text;
    }
    return node;
  }

  function isJsonMediaType(contentType) {
    return typeof contentType === 'string' && JSON_MEDIA_TYPE.test(contentType);
  }

  function parseSuccessBody(text, contentType) {
    if (!text || !isJsonMediaType(contentType)) {
      return null;
    }
    return JSON.parse(text);
  }

  function parseJson(raw) {
    try {
      return JSON.parse(raw);
    } catch (error) {
      console.error('chat: malformed event payload', error);
      return null;
    }
  }

  function labelOf(labels, key) {
    return labels[key] ?? '';
  }

  function buildMessageRow(row, ctx) {
    const isUser = row.kind === 'user';
    const text = el('span', 'tm-text');
    const tail = appendText(text, row.text);
    if (isStreaming(row) && ctx.caret) {
      tail.appendChild(el('span', 'qw-caret'));
    }
    const line = el('div', isUser ? 'tm-row tm-user' : 'tm-row tm-assistant');
    line.append(el('span', 'tm-mark', isUser ? '>' : '⏺'), text);
    return line;
  }

  function startChunk(host) {
    const chunk = el('span', 'tm-chunk');
    chunk.appendChild(document.createTextNode(''));
    host.appendChild(chunk);
    return chunk;
  }

  function isFullChunk(node) {
    return node.length >= CHUNK_CHARS && node.data.endsWith('\n');
  }

  function appendText(host, text) {
    let chunk = host.lastElementChild ?? startChunk(host);
    let rest = text;
    while (rest !== '') {
      if (isFullChunk(chunk.firstChild)) chunk = startChunk(host);
      const node = chunk.firstChild;
      const cut = rest.indexOf('\n', Math.max(0, CHUNK_CHARS - node.length - 1));
      const end = cut < 0 ? rest.length : cut + 1;
      node.appendData(rest.slice(0, end));
      rest = rest.slice(end);
    }
    return chunk;
  }

  function buildToolResult(row) {
    const body = el('pre', row.isError ? 'tm-result-body chat-result-error' : 'tm-result-body', row.result);
    const result = el('div', 'tm-result');
    result.append(el('span', 'tm-branch', '⎿'), body);
    return result;
  }

  function buildToolRow(row) {
    const call = el('span', 'tm-call');
    call.append(el('strong', null, row.toolName), '(', el('span', 'tm-args', row.args), ')');
    const head = el('summary', 'tm-tool-head');
    head.append(el('span', 'tm-mark', '⏺'), call);
    const tool = el('details', 'tm-tool');
    tool.appendChild(head);
    if (row.result !== null) {
      tool.appendChild(buildToolResult(row));
    }
    return tool;
  }

  function toggleOption(selected, index, multi) {
    if (selected.includes(index)) {
      return selected.filter((item) => item !== index);
    }
    return multi ? [...selected, index].sort((x, y) => x - y) : [index];
  }

  function radioTarget(key, index, count) {
    if (key === 'ArrowDown' || key === 'ArrowRight') {
      return (index + 1) % count;
    }
    if (key === 'ArrowUp' || key === 'ArrowLeft') {
      return (index - 1 + count) % count;
    }
    return null;
  }

  function answersReady(states) {
    return states.every((state) => state.selected.length > 0 || state.text.trim() !== '');
  }

  function questionDecisionBody(states) {
    const answers = states.map((state) => ({
      selected: [...state.selected].sort((x, y) => x - y),
      text: state.text.trim(),
    }));
    return { decision: DECISION_ANSWER, answers };
  }

  function applyAnswerChange(state, change) {
    if (change.select !== undefined) {
      return { ...state, selected: [change.select] };
    }
    if (change.pick !== undefined) {
      return { ...state, selected: toggleOption(state.selected, change.pick, change.multi) };
    }
    return { ...state, text: change.text };
  }

  function updateAnswers(states, index, change) {
    return states.map((state, position) => (position === index ? applyAnswerChange(state, change) : state));
  }

  function applyOptionState(button, choice, state, multi) {
    button.setAttribute('aria-checked', String(state.selected.includes(choice)));
    if (!multi) {
      const stop = state.selected.length > 0 ? state.selected[0] : 0;
      button.setAttribute('tabindex', choice === stop ? '0' : '-1');
    }
  }

  function buildOptionButton(option, multi, onPick) {
    const button = el('button', 'chat-question-option');
    button.type = 'button';
    button.setAttribute('role', multi ? 'checkbox' : 'radio');
    button.append(el('span', 'chat-question-option-label', option.label));
    if (option.description) {
      button.append(el('span', 'chat-question-option-desc', option.description));
    }
    button.addEventListener('click', onPick);
    return button;
  }

  function bindArrowKeys(optionsNode, buttons, onSelect) {
    optionsNode.addEventListener('keydown', (event) => {
      const from = buttons.indexOf(event.target);
      const to = from < 0 ? null : radioTarget(event.key, from, buttons.length);
      if (to === null) {
        return;
      }
      event.preventDefault();
      buttons[to].focus();
      onSelect(to);
    });
  }

  function buildQuestionBlock(question, index, ctx, onChange) {
    const multi = question.multiSelect === true;
    const choices = question.options ?? [];
    const block = el('div', 'chat-question-block');
    if (question.header) {
      block.append(el('span', 'chat-question-header', question.header));
    }
    block.append(el('span', 'chat-question-text', question.question));
    if (multi) {
      block.append(el('span', 'chat-question-multi', labelOf(ctx.labels, KEY_QUESTION_MULTI)));
    }
    const optionsNode = el('div', 'chat-question-options');
    optionsNode.setAttribute('role', multi ? 'group' : 'radiogroup');
    optionsNode.setAttribute('aria-label', question.question);
    const buttons = choices.map((option, choice) => buildOptionButton(option, multi, () => {
      onChange(index, { pick: choice, multi });
    }));
    optionsNode.append(...buttons);
    if (!multi) {
      bindArrowKeys(optionsNode, buttons, (choice) => onChange(index, { select: choice }));
    }
    const input = el('input', 'chat-question-other');
    input.type = 'text';
    input.placeholder = labelOf(ctx.labels, KEY_QUESTION_HINT);
    input.setAttribute('aria-label', labelOf(ctx.labels, KEY_QUESTION_OTHER));
    input.addEventListener('input', () => onChange(index, { text: input.value }));
    block.append(optionsNode, input);
    const refresh = (state) => {
      buttons.forEach((button, choice) => applyOptionState(button, choice, state, multi));
    };
    return { node: block, refresh };
  }

  function buildQuestionCard(row, ctx) {
    const card = el('div', 'chat-perm chat-question-card');
    card.setAttribute('role', 'group');
    card.setAttribute('aria-label', labelOf(ctx.labels, KEY_QUESTION_ARIA));
    let states = row.questions.map(() => ({ selected: [], text: '' }));
    const answer = el('button', 'chat-question-answer', labelOf(ctx.labels, KEY_QUESTION_ANSWER));
    const skip = el('button', 'chat-question-skip', labelOf(ctx.labels, KEY_QUESTION_SKIP));
    answer.type = 'button';
    skip.type = 'button';
    answer.disabled = true;
    const controls = [answer, skip];
    const blocks = row.questions.map((question, index) => buildQuestionBlock(question, index, ctx, (position, change) => {
      states = updateAnswers(states, position, change);
      blocks[position].refresh(states[position]);
      answer.disabled = !answersReady(states);
    }));
    blocks.forEach((block, index) => block.refresh(states[index]));
    answer.addEventListener('click', () => ctx.answer(row.requestId, states, controls));
    skip.addEventListener('click', () => ctx.decide(row.requestId, DECISION_DENY, controls));
    const actions = el('div', 'chat-question-actions');
    actions.append(answer, skip);
    card.append(
      el('span', 'chat-perm-title', labelOf(ctx.labels, KEY_QUESTION_ARIA)),
      ...blocks.map((block) => block.node),
      el('span', 'chat-perm-notice', labelOf(ctx.labels, KEY_QUESTION_NOTICE)),
      actions
    );
    return card;
  }

  function buildDecisionButtons(row, ctx) {
    const allow = el('button', 'chat-perm-allow', labelOf(ctx.labels, KEY_PERM_ALLOW));
    const deny = el('button', 'chat-perm-deny', labelOf(ctx.labels, KEY_PERM_DENY));
    const buttons = [allow, deny];
    allow.type = 'button';
    deny.type = 'button';
    allow.addEventListener('click', () => ctx.decide(row.requestId, DECISION_ALLOW, buttons));
    deny.addEventListener('click', () => ctx.decide(row.requestId, DECISION_DENY, buttons));
    return { allow, buttons };
  }

  function truncatedNotices(ctx) {
    return [
      el('span', 'chat-detail-warning', labelOf(ctx.labels, KEY_DETAIL_TRUNCATED)),
      el('span', 'chat-detail-denied', labelOf(ctx.labels, KEY_DETAIL_DENIED)),
    ];
  }

  function detailNotices(row, ctx) {
    if (row.detailTruncated) {
      return truncatedNotices(ctx);
    }
    if (needsExpansion(row.detail, false)) {
      return [el('span', 'chat-detail-notice', labelOf(ctx.labels, KEY_DETAIL_MUST_EXPAND))];
    }
    return [];
  }

  function buildDetailNodes(row, ctx, allow) {
    const notices = detailNotices(row, ctx);
    allow.disabled = !canAllow(row.detail, row.detailTruncated, false);
    if (!needsExpansion(row.detail, row.detailTruncated)) {
      return [...notices, ...(row.detail === '' ? [] : [el('pre', 'chat-detail', row.detail)])];
    }
    const pre = el('pre', 'chat-detail', previewOf(row.detail));
    const toggle = el('button', 'chat-detail-toggle', labelOf(ctx.labels, KEY_DETAIL_SHOW_FULL));
    toggle.type = 'button';
    toggle.addEventListener('click', () => {
      pre.textContent = row.detail;
      pre.classList.add('is-expanded');
      toggle.hidden = true;
      allow.disabled = !canAllow(row.detail, row.detailTruncated, true);
    });
    return [...notices, pre, toggle];
  }

  function buildPendingDecision(row, ctx) {
    const { allow, buttons } = buildDecisionButtons(row, ctx);
    const nodes = [
      ...buildDetailNodes(row, ctx, allow),
      el('span', 'chat-perm-question', labelOf(ctx.labels, KEY_PERM_QUESTION)),
    ];
    return [...nodes, ...buttons];
  }

  function permissionNotice(row, ctx) {
    if (row.questions.length > 0) {
      return [];
    }
    return [el('span', 'chat-perm-notice', labelOf(ctx.labels, KEY_PERM_NOTICE))];
  }

  function buildPermissionRow(row, ctx) {
    if (row.questions.length > 0 && row.decision === null) {
      return buildQuestionCard(row, ctx);
    }
    const card = el('div', 'chat-perm');
    card.setAttribute('role', 'group');
    card.setAttribute('aria-label', labelOf(ctx.labels, KEY_PERM_ARIA));
    card.append(
      el('span', 'chat-perm-title', row.toolName),
      el('span', 'chat-perm-summary', row.summary),
      ...permissionNotice(row, ctx)
    );
    if (row.decision === null) {
      card.append(...buildPendingDecision(row, ctx));
    } else {
      card.appendChild(el('span', 'chat-perm-result', `⎿ ${decisionLabel(ctx.labels, row.decision)}`));
    }
    return card;
  }

  function buildStatusRow(row, ctx) {
    return el('div', 'chat-status', eventLabel(ctx.labels, row.text));
  }

  function buildErrorRow(row, ctx) {
    return el('div', 'chat-error-row', eventLabel(ctx.labels, row.text));
  }

  const BUILDERS = new Map([
    ['user', buildMessageRow],
    ['assistant', buildMessageRow],
    ['tool', buildToolRow],
    ['permission', buildPermissionRow],
    ['status', buildStatusRow],
    ['error', buildErrorRow],
  ]);

  function buildRow(row, ctx) {
    const builder = BUILDERS.get(row.kind);
    return builder(row, ctx);
  }

  function isNearBottom(node) {
    return node.scrollHeight - node.scrollTop - node.clientHeight <= NEAR_BOTTOM_PX;
  }

  function focusBox(node) {
    node.tabIndex = -1;
    node.focus();
  }

  function focusAfterRedraw(doc, log) {
    const pending = Array.from(log.querySelectorAll?.(PENDING_SELECTOR) ?? []).find((button) => !button.disabled);
    if (pending) {
      focusBox(pending.closest(CARD_SELECTOR));
      return;
    }
    const input = doc.getElementById('chat-input');
    if (input && !input.disabled) {
      input.focus();
      return;
    }
    focusBox(log);
  }

  function updateMessageRow(node, previous, row) {
    if (row.kind !== previous.kind || (row.kind !== 'assistant' && row.kind !== 'user')) {
      return false;
    }
    const host = node.querySelector('.tm-text');
    const caret = host.querySelector('.qw-caret');
    caret?.remove();
    const grew = row.text.startsWith(previous.text);
    if (!grew) host.textContent = '';
    const tail = appendText(host, grew ? row.text.slice(previous.text.length) : row.text);
    if (caret && isStreaming(row)) tail.appendChild(caret);
    return true;
  }

  function createLogRenderer(log, ctx) {
    const nodes = new Map();
    return (rows) => {
      const follow = isNearBottom(log);
      rows.forEach((row) => {
        const cached = nodes.get(row.key);
        if (cached && cached.row === row) {
          return;
        }
        if (cached && updateMessageRow(cached.node, cached.row, row)) {
          nodes.set(row.key, { row, node: cached.node });
          return;
        }
        const node = buildRow(row, ctx);
        if (cached) {
          if (cached.node.open === true) node.open = true;
          const hadFocus = cached.node.contains(ctx.doc.activeElement);
          cached.node.replaceWith(node);
          if (hadFocus) focusAfterRedraw(ctx.doc, log);
        } else {
          log.appendChild(node);
        }
        nodes.set(row.key, { row, node });
      });
      if (follow) {
        log.scrollTop = log.scrollHeight;
      }
    };
  }

  function createFramePainter(win, paint) {
    let frame = null;
    const now = () => {
      if (frame !== null) win.cancelAnimationFrame(frame);
      frame = null;
      paint();
    };
    const later = () => {
      if (!win?.requestAnimationFrame) return paint();
      if (frame !== null) return;
      frame = win.requestAnimationFrame(() => {
        frame = null;
        paint();
      });
    };
    const flush = () => {
      if (frame !== null) now();
    };
    return { now, later, flush };
  }

  function showBanner(banner, text) {
    banner.textContent = text;
    banner.hidden = false;
  }

  function hideBanner(banner) {
    banner.textContent = '';
    banner.hidden = true;
  }

  class RequestError extends Error {
    constructor(code) {
      super(code);
      this.code = code;
    }
  }

  async function errorCodeOf(response) {
    try {
      const body = await response.json();
      return typeof body?.error === 'string' ? body.error : 'generic';
    } catch {
      return 'generic';
    }
  }

  async function postJson(url, body) {
    const init = { method: 'POST', credentials: 'same-origin' };
    if (body !== undefined) {
      init.headers = { 'Content-Type': 'application/json' };
      init.body = JSON.stringify(body);
    }
    let response;
    try {
      response = await QWSession.fetchWithTimeout(fetch, url, init);
    } catch {
      throw new RequestError('network');
    }
    if (QWSession.redirectIfSignedOut(response, globalThis)) {
      throw new RequestError('signed_out');
    }
    if (!response.ok) {
      throw new RequestError(await errorCodeOf(response));
    }
    return parseSuccessBody(await response.text(), response.headers.get('Content-Type'));
  }

  function readConfig(root) {
    return {
      labels: parseJson(root.dataset.labels) ?? {},
      leadId: root.dataset.leadId ?? '',
      messagesUrl: root.dataset.messagesUrl ?? '',
      streamUrl: root.dataset.streamUrl ?? '',
      stopUrl: root.dataset.stopUrl ?? '',
      decisionBase: root.dataset.decisionBase ?? '',
    };
  }

  function leadHref(doc) {
    return doc.getElementById('chat-root')?.dataset?.leadHref || CHAT_HREF;
  }

  function draftStore(win, leadId) {
    const key = `${DRAFT_PREFIX}${leadId}`;
    const attempt = (task) => {
      try {
        return task(win.sessionStorage);
      } catch {
        return null;
      }
    };
    return {
      read: () => attempt((storage) => storage.getItem(key)) ?? '',
      write: (text) => attempt((storage) => (text ? storage.setItem(key, text) : storage.removeItem(key))),
    };
  }

  function restoreDraft(doc, input, draft) {
    input.addEventListener('input', () => draft.write(input.value));
    const saved = draft.read();
    if (!saved || input.value) return;
    input.value = saved;
    fitComposer(doc, input);
  }

  function bindStart(doc, win, labels) {
    const form = doc.getElementById('chat-start');
    const banner = doc.getElementById('chat-start-error');
    if (!form || !banner) {
      return;
    }
    let starting = false;
    form.addEventListener('submit', (event) => {
      event.preventDefault();
      if (starting) {
        return;
      }
      starting = true;
      const submit = form.querySelector('button[type="submit"]');
      setBusy(submit, true);
      const body = { project: form.elements.project.value, model: form.elements.model.value };
      postJson(form.getAttribute('action'), body)
        .then((session) => win.location.assign(`${leadHref(doc)}${encodeURIComponent(session.id)}`))
        .catch((error) => {
          starting = false;
          setBusy(submit, false);
          showBanner(banner, errorLabel(labels, error.code));
        });
    });
  }

  function setBusy(button, busy) {
    if (!button) {
      return;
    }
    button.disabled = busy;
    if (busy) {
      button.setAttribute('aria-busy', 'true');
    } else {
      button.removeAttribute('aria-busy');
    }
  }

  function bindStop(config, ctx) {
    const button = ctx.doc.getElementById('chat-stop');
    if (!button) {
      return;
    }
    button.addEventListener('click', () => {
      button.disabled = true;
      postJson(config.stopUrl)
        .then(() => ctx.setState(STOPPED_STATE))
        .catch((error) => {
          button.disabled = false;
          showBanner(ctx.banner, errorLabel(config.labels, error.code));
        });
    });
  }

  function isImeEnter(event) {
    return event.isComposing === true || event.keyCode === IME_KEY_CODE;
  }

  function fitComposer(doc, input) {
    const log = doc.getElementById('chat-log');
    const follow = log && isNearBottom(log);
    const top = log?.scrollTop;
    input.style.height = 'auto';
    input.style.height = `${Math.min(input.scrollHeight, COMPOSER_MAX_PX)}px`;
    if (log) log.scrollTop = follow ? log.scrollHeight : top;
  }

  function bindCompose(config, ctx) {
    const input = ctx.doc.getElementById('chat-input');
    const send = ctx.doc.getElementById('chat-send');
    if (!input || !send) {
      return;
    }
    const draft = draftStore(ctx.win, ctx.leadId);
    restoreDraft(ctx.doc, input, draft);
    const submit = () => {
      if (send.disabled) {
        return;
      }
      const check = validateDraft(input.value);
      if (!check.ok) {
        if (check.reason === 'too_long') {
          showBanner(ctx.banner, errorLabel(config.labels, 'text_too_long'));
        }
        return;
      }
      ctx.setSending(true);
      postJson(config.messagesUrl, { text: check.text })
        .then(() => {
          input.value = '';
          draft.write('');
          fitComposer(ctx.doc, input);
          hideBanner(ctx.banner);
        })
        .catch((error) => showBanner(ctx.banner, errorLabel(config.labels, error.code)))
        .finally(() => ctx.setSending(false));
    };
    send.addEventListener('click', submit);
    bindComposeInput(ctx.doc, input, submit);
  }

  function bindComposeInput(doc, input, submit) {
    input.addEventListener('input', () => fitComposer(doc, input));
    input.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && !event.shiftKey && !isImeEnter(event)) {
        event.preventDefault();
        submit();
      }
    });
  }

  function markCutReplay(ctx, config, key) {
    const log = ctx.doc?.getElementById?.('chat-log');
    if (!log) return;
    const note = ctx.doc.createElement('p');
    note.className = 'chat-note';
    note.textContent = labelOf(config.labels, key);
    log.appendChild(note);
  }

  function streamUrlAfter(url, seq) {
    return seq > 0 ? `${url}${url.includes('?') ? '&' : '?'}after=${seq}` : url;
  }

  function clearStreamClosedBanner(ctx, config) {
    if (ctx.banner.textContent === labelOf(config.labels, KEY_STREAM_CLOSED)) {
      hideBanner(ctx.banner);
    }
  }

  async function lookupLead(leadId) {
    try {
      const init = { credentials: 'same-origin', cache: 'no-store' };
      const response = await QWSession.fetchWithTimeout(globalThis.fetch, LEADS_URL, init);
      if (QWSession.redirectIfSignedOut(response, globalThis) || !response.ok) return LOOKUP_UNKNOWN;
      const { leads } = await response.json();
      if (!Array.isArray(leads)) return LOOKUP_UNKNOWN;
      return listsLead(leads, leadId) ? LOOKUP_PRESENT : LOOKUP_GONE;
    } catch {
      return LOOKUP_UNKNOWN;
    }
  }

  function listsLead(leads, leadId) {
    return leads.some((lead) => lead?.id === leadId);
  }

  function listenStream(stream, config, ctx, state) {
    const resumedAfter = state.lastSeq;
    let missed = false;
    let firstChat = true;
    stream.addEventListener(EVENT_INFO, (event) => {
      const info = parseJson(event.data);
      if (info) {
        missed = info.missed === true;
        state.delay = RETRY_MIN_MS;
        clearStreamClosedBanner(ctx, config);
        ctx.setState(info.state);
      }
    });
    stream.addEventListener(EVENT_CHAT, (event) => {
      const payload = parseJson(event.data);
      if (!payload) return;
      const seq = Number(payload.seq) || 0;
      if (firstChat && missed && seq > resumedAfter + 1) markCutReplay(ctx, config, resumedAfter > 0 ? KEY_REPLAY_GAP : KEY_REPLAY_CUT);
      firstChat = false;
      state.lastSeq = Math.max(state.lastSeq, seq);
      ctx.dispatch(payload);
    });
  }

  function createStreamLink(config, ctx) {
    const state = { source: null, lastSeq: 0, finished: false, gone: false, timer: null, delay: RETRY_MIN_MS };
    const halt = () => {
      clearTimeout(state.timer);
      state.timer = null;
      state.source?.close();
      state.source = null;
      ctx.flush?.();
    };
    const showClosed = () => showBanner(ctx.banner, labelOf(config.labels, KEY_STREAM_CLOSED));
    const lose = () => {
      if (state.gone) return;
      halt();
      state.gone = true;
      state.finished = true;
      ctx.setState(STOPPED_STATE);
      ctx.settle?.();
      showBanner(ctx.banner, errorLabel(config.labels, ERROR_NOT_FOUND));
    };
    const schedule = () => {
      if (state.timer !== null || state.finished) return;
      state.timer = setTimeout(retry, state.delay);
      state.delay = Math.min(state.delay * 2, RETRY_MAX_MS);
    };
    const idle = () => state.finished || state.source !== null || ctx.doc?.hidden === true;
    const retry = async () => {
      state.timer = null;
      if (idle()) return;
      const found = await lookupLead(config.leadId);
      if (found === LOOKUP_GONE) return lose();
      if (idle()) return;
      if (found === LOOKUP_PRESENT) return open();
      showClosed();
      schedule();
    };
    const fail = (stream) => {
      if (state.source !== stream) return;
      const refused = stream.readyState === EVENT_SOURCE_CLOSED;
      halt();
      if (refused) {
        showClosed();
        QWSession.probeSession(globalThis.fetch, globalThis);
      }
      schedule();
    };
    const open = () => {
      if (state.source || state.finished) return;
      halt();
      const stream = new EventSource(streamUrlAfter(config.streamUrl, state.lastSeq));
      state.source = stream;
      listenStream(stream, config, ctx, state);
      stream.addEventListener(EVENT_END, () => {
        state.finished = true;
        halt();
        ctx.settle?.();
      });
      stream.addEventListener('error', () => fail(stream));
    };
    const resume = () => {
      state.delay = RETRY_MIN_MS;
      open();
    };
    return { open, resume, pause: halt, lose };
  }

  function bindStream(config, ctx) {
    const link = createStreamLink(config, ctx);
    ctx.doc?.addEventListener?.(LEADS_EVENT, (event) => {
      if (config.leadId && Array.isArray(event.detail) && !listsLead(event.detail, config.leadId)) link.lose();
    });
    QWSession.pauseWhenHidden({ doc: ctx.doc, pause: link.pause, resume: link.resume });
    if (ctx.doc?.hidden !== true) link.open();
  }

  function bindLead(doc, config, win) {
    const log = doc.getElementById('chat-log');
    const banner = doc.getElementById('chat-error');
    const stateChip = doc.getElementById('chat-state');
    if (!log || !banner || !stateChip) {
      return;
    }
    const reduceMotion = Boolean(win.QWTyping?.prefersReducedMotion?.(win));
    const ctx = {
      doc,
      win,
      leadId: config.leadId,
      labels: config.labels,
      banner,
      caret: !reduceMotion,
      leadState: '',
      sending: false,
      decide: (requestId, decision, buttons) => decide(config, ctx, requestId, decision, buttons),
      answer: (requestId, answers, buttons) => answerQuestion(config, ctx, requestId, answers, buttons),
      setState: (state) => setLeadState(ctx, stateChip, state),
      setSending: (sending) => {
        ctx.sending = sending;
        applyControls(ctx);
      },
      refreshContext: createRequestGate(() => refreshContext(doc, win)),
      dispatch: null,
    };
    const render = createLogRenderer(log, ctx);
    let state = INITIAL_STATE;
    const painter = createFramePainter(win, () => render(state.rows));
    ctx.flush = painter.flush;
    ctx.dispatch = (event) => {
      const next = applyEvent(state, event);
      if (next === state) {
        return;
      }
      const prevLeadState = ctx.leadState;
      state = next;
      if (event.state) {
        ctx.setState(event.state);
      }
      if (event.kind === 'assistant_delta') painter.later();
      else painter.now();
      if (shouldRefreshContext(event, prevLeadState)) {
        ctx.refreshContext();
      }
    };
    ctx.settle = () => {
      state = settlePending(state);
      painter.now();
    };
    bindStop(config, ctx);
    bindCompose(config, ctx);
    bindStream(config, ctx);
  }

  function setDisabled(doc, ids, disabled) {
    for (const id of ids) {
      const node = doc.getElementById(id);
      if (node) {
        node.disabled = disabled;
      }
    }
  }

  function applyControls(ctx) {
    const sendable = canSend(ctx.leadState, ctx.sending);
    setDisabled(ctx.doc, ['chat-input', 'chat-send'], !sendable);
    setDisabled(ctx.doc, ['chat-stop'], ctx.leadState === STOPPED_STATE);
  }

  function setLeadState(ctx, chip, state) {
    const name = String(state ?? '');
    const label = labelOf(ctx.labels, STATE_PREFIX + name) || name;
    chip.textContent = label;
    chip.dataset.state = name;
    ctx.leadState = name;
    syncSidebarLead(ctx.doc, ctx.leadId, name, label);
    applyControls(ctx);
  }

  async function refreshContext(doc, win) {
    if (!win?.fetch || !win?.DOMParser || !win?.location?.href) {
      return;
    }
    try {
      const response = await win.fetch(win.location.href, {
        credentials: 'same-origin',
        headers: { Accept: 'text/html' },
        signal: AbortSignal.timeout(REFRESH_TIMEOUT_MS),
      });
      if (QWSession.redirectIfSignedOut(response, win) || !response.ok) {
        return;
      }
      const nextDoc = new win.DOMParser().parseFromString(await response.text(), 'text/html');
      if (!patch.reloadWhenRestyled(doc, nextDoc, win) && replaceContext(doc, nextDoc)) {
        patch.announceRefresh(doc, win.CustomEvent);
      }
    } catch {
      return;
    }
  }

  function decide(config, ctx, requestId, decision, buttons) {
    submitDecision(config, ctx, requestId, { decision }, buttons);
  }

  function answerQuestion(config, ctx, requestId, answers, buttons) {
    submitDecision(config, ctx, requestId, questionDecisionBody(answers), buttons);
  }

  function submitDecision(config, ctx, requestId, body, buttons) {
    const previous = buttons.map((button) => button.disabled);
    const pressed = buttons.find((button) => button === ctx.doc?.activeElement);
    const card = pressed?.closest(CARD_SELECTOR);
    if (card) focusBox(card);
    buttons.forEach((button) => {
      button.disabled = true;
    });
    const url = `${config.decisionBase}/permissions/${encodeURIComponent(requestId)}`;
    postJson(url, body).catch((error) => {
      if (error.code === ERROR_UNKNOWN_REQUEST) return;
      buttons.forEach((button, index) => {
        button.disabled = previous[index];
      });
      showBanner(ctx.banner, errorLabel(config.labels, error.code));
      if (card && ctx.doc.activeElement === card) pressed.focus();
    });
  }

  function boot(doc, win) {
    const rootNode = doc.getElementById('chat-root');
    if (!rootNode) {
      return;
    }
    const config = readConfig(rootNode);
    doc.addEventListener(LEADS_EVENT, (event) => syncLeadChips(doc, event.detail, config.labels));
    bindStart(doc, win, config.labels);
    if (config.leadId !== '') {
      bindLead(doc, config, win);
    }
  }
})(globalThis);
