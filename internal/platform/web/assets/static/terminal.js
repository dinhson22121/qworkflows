(function () {
  const session = globalThis.QWSession ?? (typeof require === 'function' ? require('./session.js') : null);
  const terminal = document.getElementById('terminal');
  if (!terminal) {
    return;
  }

  const typing = globalThis.QWTyping;
  const TICK_MS = 28;
  const NEAR_BOTTOM_PX = 48;
  const MAX_ANIMATED_BACKLOG = 40;
  const MAX_ROW_TYPING_MS = 1500;
  const MAX_ROW_TYPING_CHARS = 400;
  const TAIL_LIMIT = 500;
  const MAX_TERMINAL_ROWS = 2000;
  const MAX_SYNC_PAGES = 20;
  const CONNECTION_CHIP_ID = 'agent-connection';
  const HISTORY_NOTE_ID = 'agent-history-note';
  const JUMP_LATEST_ID = 'terminal-jump-latest';

  const config = {
    messagesUrl: terminal.dataset.messagesUrl,
    streamUrl: terminal.dataset.streamUrl,
    agentId: terminal.dataset.agentId,
    labelLines: terminal.dataset.labelLines ?? '',
    labelRunning: terminal.dataset.labelRunning ?? '',
    labelResultError: terminal.dataset.labelResultError ?? '',
    labelReconnecting: terminal.dataset.labelReconnecting ?? '',
  };

  const rows = new Map();
  const queue = [];
  const reduceMotion = typing.prefersReducedMotion(window);
  let typingActive = false;
  let typingTimer = null;
  let lastSeq = 0;
  let epoch = null;
  let historyLoaded = false;
  let fetchInFlight = false;
  let pendingRefresh = false;
  let pendingReFetchAfter = null;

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

  function parseJson(raw) {
    try {
      return JSON.parse(raw);
    } catch (error) {
      console.error('terminal: malformed event payload', error);
      return null;
    }
  }

  function toMessage(raw) {
    if (!raw || !Number.isInteger(raw.seq)) {
      return null;
    }
    const role = raw.role === 'user' || raw.role === 'tool' ? raw.role : 'assistant';
    return {
      seq: raw.seq,
      role,
      text: raw.text ?? '',
      toolName: raw.toolName ?? '',
      result: raw.result ?? '',
      hasResult: raw.hasResult === true,
      isError: raw.isError === true,
    };
  }

  function register(message) {
    const record = {
      message,
      typed: false,
      element: null,
      host: null,
      textNode: null,
      caret: null,
      callNode: null,
      runNode: null,
      resultNode: null,
    };
    rows.set(message.seq, record);
    lastSeq = Math.max(lastSeq, message.seq);
    return record;
  }

  function isNearBottom() {
    return terminal.scrollHeight - terminal.scrollTop - terminal.clientHeight <= NEAR_BOTTOM_PX;
  }

  function setJumpLatest(visible) {
    const button = document.getElementById(JUMP_LATEST_ID);
    if (button) {
      button.hidden = !visible;
    }
  }

  function jumpToLatest() {
    terminal.scrollTop = terminal.scrollHeight;
    setJumpLatest(false);
  }

  function settleScroll(shouldFollow, rowsBefore) {
    if (shouldFollow) {
      jumpToLatest();
    } else if (terminal.children.length > rowsBefore) {
      setJumpLatest(true);
    }
  }

  function follow(update) {
    const shouldFollow = isNearBottom();
    const rowsBefore = terminal.children.length;
    update();
    settleScroll(shouldFollow, rowsBefore);
  }

  function mount(record) {
    const { message } = record;
    if (message.role === 'tool') {
      mountTool(record);
      return;
    }
    const isUser = message.role === 'user';
    const row = el('div', isUser ? 'tm-row tm-user' : 'tm-row tm-assistant');
    const host = el('span', 'tm-text');
    record.textNode = document.createTextNode('');
    host.appendChild(record.textNode);
    row.append(el('span', 'tm-mark', isUser ? '>' : '⏺'), host);
    record.element = row;
    record.host = host;
    terminal.appendChild(row);
    trimOldestRows();
  }

  function trimOldestRows() {
    const excess = terminal.children.length - MAX_TERMINAL_ROWS;
    if (excess <= 0) return;
    const heightBefore = terminal.scrollHeight;
    for (let i = 0; i < excess; i += 1) {
      terminal.removeChild(terminal.firstChild);
    }
    terminal.scrollTop = Math.max(0, terminal.scrollTop - (heightBefore - terminal.scrollHeight));
  }

  function mountTool(record) {
    const args = el('span', 'tm-args');
    record.textNode = document.createTextNode('');
    args.appendChild(record.textNode);
    const call = el('span', 'tm-call');
    call.append(el('strong', null, record.message.toolName), '(', args, ')');
    const head = el('div', 'tm-tool-head');
    head.append(el('span', 'tm-mark', '⏺'), call);
    const tool = el('div', 'tm-tool');
    tool.appendChild(head);
    record.element = tool;
    record.host = args;
    record.callNode = call;
    terminal.appendChild(tool);
    trimOldestRows();
  }

  function startCaret(record) {
    record.caret = el('span', 'qw-caret');
    record.host.appendChild(record.caret);
  }

  function finish(record) {
    record.textNode.data = record.message.text;
    if (record.caret) {
      record.caret.remove();
      record.caret = null;
    }
    record.typed = true;
    refresh(record);
  }

  function refresh(record) {
    if (!record.typed || record.message.role !== 'tool') {
      return;
    }
    syncRunning(record);
    syncResult(record);
  }

  function syncRunning(record) {
    record.runNode?.remove();
    record.runNode = null;
    if (record.message.hasResult) {
      return;
    }
    record.runNode = el('span', 'qw-run', config.labelRunning);
    record.callNode.appendChild(record.runNode);
  }

  function syncResult(record) {
    record.resultNode?.remove();
    record.resultNode = null;
    const { message } = record;
    if (!message.hasResult) {
      return;
    }
    const summary = typing.summarizeResult(message.result);
    const body = el('pre', 'tm-result-body', message.result);
    const content = el('div', 'tm-result-content');
    if (summary.collapsed || message.isError) {
      const label = message.isError
        ? config.labelResultError
        : typing.formatLines(config.labelLines, summary.lines);
      body.hidden = true;
      content.appendChild(buildToggle(label, summary.preview, body));
    }
    content.appendChild(body);
    const result = el('div', 'tm-result');
    result.append(el('span', 'tm-branch', '⎿'), content);
    record.element.appendChild(result);
    record.resultNode = result;
  }

  function buildToggle(label, preview, body) {
    const toggle = el('button', 'tm-toggle', label);
    toggle.type = 'button';
    toggle.title = preview;
    toggle.setAttribute('aria-expanded', 'false');
    toggle.addEventListener('click', () => {
      const expanded = toggle.getAttribute('aria-expanded') !== 'true';
      toggle.setAttribute('aria-expanded', String(expanded));
      body.hidden = !expanded;
    });
    return toggle;
  }

  function scheduleTick(record, shown, elapsedMs) {
    typingTimer = setTimeout(() => tick(record, shown, elapsedMs), TICK_MS);
  }

  function isTypingBudgetSpent(elapsedMs, shown) {
    return elapsedMs >= MAX_ROW_TYPING_MS || shown >= MAX_ROW_TYPING_CHARS;
  }

  function tick(record, shown, elapsedMs) {
    const { text } = record.message;
    const next = typing.nextChunk(text, shown, Math.random);
    const spent = elapsedMs + TICK_MS;
    const finished = !typing.isTyping(next, text.length);
    if (finished || isTypingBudgetSpent(spent, next)) {
      completeActive(record, !finished);
      return;
    }
    follow(() => {
      record.textNode.data = text.slice(0, next);
    });
    scheduleTick(record, next, spent);
  }

  function completeActive(record, capped) {
    follow(() => finish(record));
    typingActive = false;
    if (capped) {
      flushQueue();
    }
    drain();
  }

  function renderInstantly(record) {
    follow(() => {
      mount(record);
      finish(record);
    });
  }

  function flushQueue() {
    while (queue.length > 0) {
      renderInstantly(queue.shift());
    }
  }

  function drain() {
    const animateBacklog = !reduceMotion && typing.isWithinBacklog(queue.length, MAX_ANIMATED_BACKLOG);
    while (!typingActive && queue.length > 0) {
      const record = queue.shift();
      if (!animateBacklog || !typing.isTyping(0, record.message.text.length)) {
        renderInstantly(record);
        continue;
      }
      follow(() => mount(record));
      typingActive = true;
      startCaret(record);
      scheduleTick(record, 0, 0);
    }
  }

  function applyUpdate(record, message) {
    record.message = message;
    if (record.typed) {
      follow(() => refresh(record));
    }
  }

  function applyIncomingMessage(message) {
    if (!message) {
      return;
    }
    const existing = rows.get(message.seq);
    if (existing) {
      applyUpdate(existing, message);
      return;
    }
    if (message.seq <= lastSeq) {
      return;
    }
    queue.push(register(message));
    drain();
  }

  function onMessage(event) {
    const payload = parseJson(event.data);
    if (payload?.agentId !== config.agentId) {
      return;
    }
    if (payload.message) {
      applyIncomingMessage(toMessage(payload.message));
      return;
    }
    if (!Number.isInteger(payload.seq)) {
      return;
    }
    if (payload.seq <= lastSeq) {
      requestFetch(payload.seq - 1);
      return;
    }
    requestFetch(null);
  }

  function onAgentChanged(event) {
    const payload = parseJson(event.data);
    if (payload?.agentId !== config.agentId) {
      return;
    }
    if (typeof payload.epoch === 'number' && epoch !== null && payload.epoch !== epoch) {
      resetTerminal();
      loadTail().catch((error) => console.error('terminal: could not reload history', error));
    }
    setAgentStatus(payload);
  }

  function setAgentStatus(payload) {
    const status = document.getElementById('agent-status');
    if (!status) {
      return;
    }
    const running = payload.status === 'running';
    status.classList.toggle('is-running', running);
    status.textContent = (running ? status.dataset.labelRunning : status.dataset.labelFinished) ?? '';
  }

  function resetTerminal() {
    clearTimeout(typingTimer);
    typingTimer = null;
    typingActive = false;
    rows.clear();
    queue.length = 0;
    lastSeq = 0;
    epoch = null;
    historyLoaded = false;
    setHistoryNote(false);
    terminal.replaceChildren();
  }

  function setConnectionState(reconnecting) {
    const chip = document.getElementById(CONNECTION_CHIP_ID);
    if (!chip) {
      return;
    }
    chip.textContent = reconnecting ? config.labelReconnecting : '';
    chip.hidden = !reconnecting;
  }

  function isEpochMismatch(body) {
    const incoming = body?.agent?.epoch;
    return typeof incoming === 'number' && epoch !== null && incoming !== epoch;
  }

  function setHistoryNote(unavailable) {
    const note = document.getElementById(HISTORY_NOTE_ID);
    if (note) {
      note.hidden = !unavailable;
    }
  }

  function renderHistory(body) {
    if (isEpochMismatch(body)) {
      resetTerminal();
      return false;
    }
    const shouldFollow = !historyLoaded || isNearBottom();
    const rowsBefore = terminal.children.length;
    if (typeof body?.agent?.epoch === 'number') {
      epoch = body.agent.epoch;
    }
    const messages = Array.isArray(body?.messages) ? body.messages : [];
    const unavailable = body?.historyUnavailable === true;
    if (unavailable || messages.length > 0) {
      setHistoryNote(unavailable);
    }
    let queued = false;
    for (const raw of messages) {
      const message = toMessage(raw);
      if (!message) {
        continue;
      }
      const existing = rows.get(message.seq);
      if (existing) {
        applyUpdate(existing, message);
        continue;
      }
      const record = register(message);
      if (queue.length > 0 || typingActive) {
        queue.push(record);
        queued = true;
        continue;
      }
      mount(record);
      finish(record);
    }
    if (queued) {
      drain();
    }
    settleScroll(shouldFollow, rowsBefore);
    return true;
  }

  function fetchMessages(query) {
    return session.fetchWithTimeout(globalThis.fetch, `${config.messagesUrl}?${query}`, { credentials: 'same-origin' })
      .then((response) => {
        if (session.redirectIfSignedOut(response, globalThis)) {
          throw new Error('history request redirected to login');
        }
        if (!response.ok) {
          throw new Error(`history request failed with status ${response.status}`);
        }
        return response.json();
      });
  }

  function loadTail() {
    return fetchMessages(`tail=${TAIL_LIMIT}`).then((body) => {
      if (!renderHistory(body)) {
        return loadTail();
      }
      historyLoaded = true;
      return undefined;
    });
  }

  async function catchUpFrom(startAfter) {
    let cursor = Math.max(0, startAfter);
    for (let page = 0; page < MAX_SYNC_PAGES; page += 1) {
      const body = await fetchMessages(`after=${cursor}`);
      if (!renderHistory(body)) {
        await loadTail();
        return;
      }
      if (body.hasMore !== true) {
        return;
      }
      cursor = typeof body.nextAfter === 'number' && body.nextAfter > cursor ? body.nextAfter : lastSeq;
    }
  }

  function requestFetch(olderAfter) {
    if (olderAfter !== null && olderAfter !== undefined) {
      const target = Math.max(0, olderAfter);
      pendingReFetchAfter = pendingReFetchAfter === null ? target : Math.min(pendingReFetchAfter, target);
    } else {
      pendingRefresh = true;
    }
    if (fetchInFlight) {
      return Promise.resolve();
    }
    return drainFetches();
  }

  async function drainFetches() {
    if (fetchInFlight) {
      return;
    }
    fetchInFlight = true;
    try {
      while (pendingRefresh || pendingReFetchAfter !== null) {
        const startAfter = pendingReFetchAfter !== null ? pendingReFetchAfter : lastSeq;
        pendingRefresh = false;
        pendingReFetchAfter = null;
        await catchUpFrom(startAfter);
      }
    } catch (error) {
      console.error('terminal: could not sync history', error);
    } finally {
      fetchInFlight = false;
    }
  }

  function syncHistory() {
    if (!historyLoaded) {
      return loadTail().catch((error) => console.error('terminal: could not sync history', error));
    }
    return requestFetch(null);
  }

  function openStream() {
    const stream = globalThis.QWStream && typeof globalThis.QWStream.shared === 'function'
      ? globalThis.QWStream.shared()
      : new EventSource(config.streamUrl || '/api/events');
    stream.addEventListener('open', () => {
      setConnectionState(false);
      syncHistory();
    });
    stream.addEventListener('error', () => {
      setConnectionState(true);
      session?.probeSession(globalThis.fetch, config.messagesUrl, globalThis);
    });
    stream.addEventListener('message', onMessage);
    stream.addEventListener('agent_changed', onAgentChanged);
  }

  terminal.addEventListener('scroll', () => {
    if (isNearBottom()) {
      setJumpLatest(false);
    }
  });
  const jumpButton = document.getElementById(JUMP_LATEST_ID);
  if (jumpButton) {
    jumpButton.addEventListener('click', jumpToLatest);
  }

  loadTail()
    .catch((error) => console.error('terminal: could not load history', error))
    .finally(openStream);
})();
