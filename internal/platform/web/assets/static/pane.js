(function (root) {
  'use strict';

  const POLL_ACTIVE_MS = 1000;
  const POLL_CHAT_MS = 2000;
  const POLL_IDLE_MS = 10000;
  const NOTE_POLLS = 4;
  const DRAFT_KEY_PREFIX = 'qw_pane_draft:';
  const MAX_BACKOFF_MS = 10000;
  const REQUEST_TIMEOUT_MS = 5000;
  const NEAR_BOTTOM_PX = 24;
  const IME_KEY_CODE = 229;
  const REFRESHED_EVENT = 'qw:refreshed';
  const TAB_CHANGE_EVENT = 'qw:tabchange';
  const TABS_EVENT = 'qw:tabsavailable';
  const QWSession = root.QWSession ?? (typeof require === 'function' ? require('./session.js') : null);

  function buildPaneUrl(agentId, suffix = '') {
    return '/api/panes/' + encodeURIComponent(String(agentId ?? '')) + suffix;
  }

  function nextDelay(errors, active, base = POLL_ACTIVE_MS) {
    if (!active) return POLL_IDLE_MS;
    if (errors <= 0) return base;
    return Math.min(MAX_BACKOFF_MS, base * Math.pow(2, errors));
  }

  function isNearBottom(el, threshold = NEAR_BOTTOM_PX) {
    if (!el) return true;
    return el.scrollHeight - el.clientHeight - el.scrollTop <= threshold;
  }

  function shouldSendOnKeydown(event) {
    return Boolean(event && event.key === 'Enter' && !event.shiftKey && !event.isComposing && event.keyCode !== IME_KEY_CODE);
  }

  function readLabels(el) {
    const d = el?.dataset || {};
    return {
      open: d.labelOpen || '',
      ended: d.labelEnded || '',
      sent: d.labelSent || '',
      stale: d.labelStale || '',
      questionChanged: d.labelQuestionChanged || '',
      keyUp: d.labelKeyUp || '',
      keyDown: d.labelKeyDown || '',
      keyEnter: d.labelKeyEnter || '',
      network: d.labelErrNetwork || '',
      unavailable: d.labelErrUnavailable || '',
      busy: d.labelErrBusy || '',
      pasteUnsent: d.labelErrPasteUnsent || '',
      writingOff: d.labelErrWritingOff || '',
      questionOpen: d.labelErrQuestionOpen || '',
      textTooLong: d.labelErrTextTooLong || '',
      generic: d.labelErrGeneric || '',
    };
  }

  function errorMessage(code, labels) {
    const map = {
      pane_unavailable: labels.unavailable,
      pane_busy: labels.busy,
      paste_unsent: labels.pasteUnsent,
      writing_off: labels.writingOff,
      question_open: labels.questionOpen,
      question_changed: labels.questionChanged,
      text_too_long: labels.textTooLong,
      network: labels.network,
    };
    return map[code] || labels.generic;
  }

  function timedFetch(fetchFn, url, init, timers) {
    if (QWSession?.fetchWithTimeout) {
      return QWSession.fetchWithTimeout(fetchFn, url, init, timers, REQUEST_TIMEOUT_MS);
    }
    const controller = new AbortController();
    const id = timers.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    return Promise.resolve(fetchFn(url, { ...init, signal: controller.signal })).finally(() => timers.clearTimeout(id));
  }

  function redirectIfSignedOut(response, win) {
    if (QWSession?.redirectIfSignedOut) return QWSession.redirectIfSignedOut(response, win);
    if (response?.status === 401) {
      win.location.assign('/login');
      return true;
    }
    return false;
  }

  function writeScreen(screenEl, wrapEl, text, lastText) {
    if (text === lastText) return lastText;
    const atBottom = isNearBottom(wrapEl);
    const prevTop = wrapEl ? wrapEl.scrollTop : 0;
    screenEl.textContent = text;
    if (wrapEl) {
      wrapEl.scrollTop = atBottom ? wrapEl.scrollHeight : prevTop;
    }
    return text;
  }

  function renderKeyButtons(doc, keysEl, keys, labels, busy, onKey) {
    const named = {
      up: { label: '↑', aria: labels.keyUp },
      down: { label: '↓', aria: labels.keyDown },
      enter: { label: labels.keyEnter, aria: labels.keyEnter },
    };
    const defs = keys.map((key) => ({ key, ...(named[key] ?? { label: key, aria: key }) }));
    const shown = defs.map((def) => def.key).join(' ');
    if (keysEl.getAttribute('data-keys') === shown) {
      Array.from(keysEl.children).forEach((btn) => {
        btn.setAttribute('aria-disabled', String(busy));
      });
      return;
    }
    keysEl.setAttribute('data-keys', shown);
    const buttons = defs.map((def) => {
      const btn = doc.createElement('button');
      btn.setAttribute('type', 'button');
      btn.classList.add('pane-btn', 'pane-key-btn');
      btn.setAttribute('data-pane-key', def.key);
      btn.setAttribute('aria-label', def.aria);
      btn.setAttribute('aria-disabled', String(busy));
      btn.textContent = def.label;
      btn.addEventListener('click', () => onKey(def.key));
      return btn;
    });
    keysEl.replaceChildren(...buttons);
  }

  function ensureOpenButton(doc, labels, visible) {
    const footer = doc.querySelector('.ws-pane .chat-readonly');
    if (!footer) return;
    let btn = footer.querySelector('.pane-open-btn');
    if (!visible) {
      if (btn) btn.hidden = true;
      return;
    }
    if (!btn) {
      btn = doc.createElement('button');
      btn.setAttribute('type', 'button');
      btn.classList.add('pane-open-btn');
      btn.setAttribute('data-tab-choice', 'pane');
      btn.textContent = labels.open;
      footer.appendChild(btn);
    }
    btn.hidden = false;
  }

  function collectNodes(doc) {
    return {
      panel: doc.getElementById('ws-panel'),
      tab: doc.getElementById('ws-tab-pane'),
      root: doc.getElementById('ws-pane-pane'),
      name: doc.getElementById('ws-pane-name'),
      status: doc.getElementById('ws-pane-status'),
      wrap: doc.getElementById('ws-pane-screen-wrap'),
      screen: doc.getElementById('ws-pane-screen'),
      controls: doc.getElementById('ws-pane-controls'),
      readonly: doc.getElementById('ws-pane-readonly'),
      questionHint: doc.getElementById('ws-pane-question-hint'),
      questionChat: doc.getElementById('ws-pane-question-chat'),
      keys: doc.getElementById('ws-pane-keys'),
      compose: doc.getElementById('ws-pane-compose'),
      input: doc.getElementById('ws-pane-input'),
      esc: doc.getElementById('ws-pane-esc'),
      send: doc.getElementById('ws-pane-send'),
    };
  }

  function applyControls(ctx) {
    const { doc, nodes, state, labels } = ctx;
    nodes.controls.hidden = !state.available;
    nodes.controls.setAttribute('data-writable', String(state.available && state.writable && !state.ended));
    if (!state.available) return;
    const locked = state.ended || !state.writable;
    const hasQuestion = !state.ended && state.writable && state.question !== '';
    nodes.readonly.hidden = state.ended || state.writable;
    nodes.compose.hidden = locked;
    nodes.questionHint.hidden = !hasQuestion;
    nodes.questionChat.hidden = !hasQuestion;
    nodes.keys.hidden = !hasQuestion;
    nodes.input.disabled = locked || hasQuestion;
    nodes.input.readOnly = state.sending;
    nodes.send.disabled = locked || hasQuestion || state.sending;
    nodes.esc.disabled = locked || state.sending;
    if (hasQuestion) {
      renderKeyButtons(doc, nodes.keys, state.keys, labels, state.sending, (key) => sendKey(ctx, key));
    } else {
      const answered = nodes.keys.contains?.(doc.activeElement);
      nodes.keys.removeAttribute('data-keys');
      nodes.keys.replaceChildren();
      if (answered && !nodes.input.disabled) nodes.input.focus();
    }
  }

  function showStatus(nodes, text) {
    nodes.status.textContent = text;
    nodes.status.hidden = text === '';
  }

  function clearTimer(ctx) {
    if (ctx.state.timer !== null) {
      ctx.timers.clearTimeout(ctx.state.timer);
      ctx.state.timer = null;
    }
  }

  function schedule(ctx) {
    clearTimer(ctx);
    const { state, doc, nodes, timers } = ctx;
    if (state.stopped || !state.agentId || doc.hidden) return;
    const shown = nodes.panel.getAttribute('data-tab');
    const chatting = shown === 'chat' && state.writable;
    const open = (shown === 'pane' || chatting) && !state.ended;
    state.timer = timers.setTimeout(() => {
      state.timer = null;
      poll(ctx);
    }, nextDelay(state.errors, open, chatting ? POLL_CHAT_MS : POLL_ACTIVE_MS));
  }

  function currentNote(state, added) {
    if (added) {
      state.note = { text: added, left: NOTE_POLLS };
    } else if (state.note) {
      state.note = state.note.left > 1 ? { ...state.note, left: state.note.left - 1 } : null;
    }
    return state.note?.text ?? '';
  }

  function setTabHidden({ doc, win, nodes }, hidden) {
    if (nodes.tab.hidden === hidden) return;
    nodes.tab.hidden = hidden;
    if (typeof win.CustomEvent === 'function') doc.dispatchEvent?.(new win.CustomEvent(TABS_EVENT));
  }

  function applyData(ctx, data, statusNote = '') {
    const { doc, nodes, state, labels } = ctx;
    state.available = true;
    state.ended = false;
    state.errors = 0;
    state.writable = Boolean(data.writable);
    state.question = String(data.question || '');
    state.keys = Array.isArray(data.keys) ? data.keys.map(String) : [];
    setTabHidden(ctx, false);
    nodes.name.textContent = String(data.name || '');
    nodes.wrap.classList.remove('is-stale');
    state.screen = writeScreen(nodes.screen, nodes.wrap, String(data.screen ?? ''), state.screen);
    showStatus(nodes, currentNote(state, statusNote));
    ensureOpenButton(doc, labels, true);
    applyControls(ctx);
  }

  function markEnded(ctx) {
    const { doc, nodes, state, labels } = ctx;
    state.ended = true;
    state.writable = false;
    state.question = '';
    nodes.wrap.classList.remove('is-stale');
    state.screen = writeScreen(nodes.screen, nodes.wrap, labels.ended, state.screen);
    showStatus(nodes, '');
    ensureOpenButton(doc, labels, false);
    applyControls(ctx);
  }

  function markError(ctx, code) {
    ctx.state.errors += 1;
    if (!ctx.state.available) return;
    ctx.nodes.wrap.classList.add('is-stale');
    showStatus(ctx.nodes, errorMessage(code, ctx.labels) || ctx.labels.stale);
  }

  async function poll(ctx) {
    const { state, fetchFn, win, timers, nodes } = ctx;
    if (state.stopped || !state.agentId || state.inFlight) return;
    state.inFlight = true;
    const reqAgent = state.agentId;
    const seq = ++state.reqSeq;
    try {
      const res = await timedFetch(fetchFn, buildPaneUrl(reqAgent), { credentials: 'same-origin', cache: 'no-store' }, timers);
      if (redirectIfSignedOut(res, win)) return;
      const body = await res.json().catch(() => ({}));
      if (reqAgent !== state.agentId || seq < state.appliedSeq) return;
      state.appliedSeq = seq;
      if (res.ok) applyData(ctx, body);
      else if (res.status === 404) {
        if (state.available) markEnded(ctx);
        else nodes.tab.hidden = true;
      } else markError(ctx, body?.error || 'pane_unavailable');
    } catch {
      if (reqAgent === state.agentId && seq >= state.appliedSeq) markError(ctx, 'network');
    } finally {
      state.inFlight = false;
      schedule(ctx);
    }
  }

  async function postAction(ctx, suffix, payload, onSuccess, note = '') {
    const { state, fetchFn, win, timers, nodes, labels } = ctx;
    if (!state.agentId || state.sending || state.ended) return;
    state.sending = true;
    applyControls(ctx);
    const reqAgent = state.agentId;
    const seq = ++state.reqSeq;
    try {
      const res = await timedFetch(fetchFn, buildPaneUrl(reqAgent, suffix), {
        method: 'POST',
        credentials: 'same-origin',
        cache: 'no-store',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      }, timers);
      if (redirectIfSignedOut(res, win)) return;
      const body = await res.json().catch(() => ({}));
      if (reqAgent !== state.agentId) return;
      state.appliedSeq = Math.max(state.appliedSeq, seq);
      handlePostResult(ctx, res, body, onSuccess, note);
    } catch {
      if (reqAgent === state.agentId) showStatus(nodes, labels.network);
    } finally {
      if (reqAgent === state.agentId) {
        state.sending = false;
        applyControls(ctx);
      }
    }
  }

  function handlePostResult(ctx, res, body, onSuccess, note) {
    if (res.ok) {
      if (onSuccess) onSuccess();
      applyData(ctx, body, note);
    } else if (res.status === 404) {
      markEnded(ctx);
    } else if (res.status === 409 && body?.error === 'question_changed') {
      if (typeof body.screen === 'string') applyData(ctx, body, ctx.labels.questionChanged);
      else {
        showStatus(ctx.nodes, ctx.labels.questionChanged);
        poll(ctx);
      }
    } else {
      showStatus(ctx.nodes, currentNote(ctx.state, errorMessage(body?.error, ctx.labels)));
    }
  }

  function readDraft(win, agentId) {
    try {
      return win.sessionStorage.getItem(DRAFT_KEY_PREFIX + agentId) ?? '';
    } catch {
      return '';
    }
  }

  function saveDraft(win, agentId, text) {
    try {
      if (text) win.sessionStorage.setItem(DRAFT_KEY_PREFIX + agentId, text);
      else win.sessionStorage.removeItem(DRAFT_KEY_PREFIX + agentId);
    } catch {
      return;
    }
  }

  function sendMessage(ctx) {
    const text = ctx.nodes.input.value;
    if (!text.trim()) return;
    postAction(ctx, '/messages', { text }, () => {
      ctx.nodes.input.value = '';
      saveDraft(ctx.win, ctx.state.agentId, '');
    }, ctx.labels.sent);
  }

  function sendKey(ctx, key) {
    postAction(ctx, '/keys', { key, question: ctx.state.question });
  }

  function resetForAgent(ctx, nextId) {
    clearTimer(ctx);
    saveDraft(ctx.win, ctx.state.agentId, ctx.nodes.input.value);
    ctx.nodes.input.value = readDraft(ctx.win, nextId);
    Object.assign(ctx.state, {
      note: null,
      sending: false,
      agentId: nextId,
      available: false,
      ended: false,
      writable: false,
      question: '',
      keys: [],
      screen: null,
      errors: 0,
      inFlight: false,
    });
    setTabHidden(ctx, true);
    ctx.nodes.controls.hidden = true;
    ctx.nodes.screen.textContent = '';
    showStatus(ctx.nodes, '');
    ensureOpenButton(ctx.doc, ctx.labels, false);
    if (nextId) poll(ctx);
  }

  function createState(agentId) {
    return {
      agentId,
      available: false,
      ended: false,
      writable: false,
      question: '',
      keys: [],
      note: null,
      screen: null,
      inFlight: false,
      sending: false,
      errors: 0,
      reqSeq: 0,
      appliedSeq: 0,
      timer: null,
      stopped: false,
    };
  }

  function bind(env) {
    const doc = env.doc ?? env.document;
    const win = env.win ?? root;
    const fetchFn = env.fetchFn ?? win.fetch?.bind(win);
    const timers = env.timers ?? root;
    const nodes = collectNodes(doc);
    if (!nodes.panel || !nodes.tab || !nodes.root || !nodes.screen || !fetchFn) return null;

    const ctx = { doc, win, fetchFn, timers, nodes, labels: readLabels(nodes.root), state: createState(nodes.panel.dataset?.agentId || '') };
    nodes.send.addEventListener('click', () => sendMessage(ctx));
    nodes.esc.addEventListener('click', () => sendKey(ctx, 'escape'));
    nodes.input.value = readDraft(win, ctx.state.agentId);
    nodes.input.addEventListener('input', () => saveDraft(win, ctx.state.agentId, nodes.input.value));
    nodes.input.addEventListener('keydown', (event) => {
      if (!shouldSendOnKeydown(event)) return;
      event.preventDefault();
      sendMessage(ctx);
    });

    const onVisibility = () => (doc.hidden ? clearTimer(ctx) : (ctx.state.agentId && poll(ctx)));
    const onTabChange = () => (nodes.panel.getAttribute('data-tab') === 'pane' && !doc.hidden && ctx.state.agentId ? poll(ctx) : schedule(ctx));
    const onRefreshed = () => {
      const nextId = nodes.panel.dataset?.agentId || '';
      if (nextId !== ctx.state.agentId) resetForAgent(ctx, nextId);
      else if (ctx.state.available && !ctx.state.ended) ensureOpenButton(doc, ctx.labels, true);
    };

    doc.addEventListener('visibilitychange', onVisibility);
    doc.addEventListener(TAB_CHANGE_EVENT, onTabChange);
    doc.addEventListener(REFRESHED_EVENT, onRefreshed);
    if (ctx.state.agentId) poll(ctx);

    return {
      stop() {
        ctx.state.stopped = true;
        clearTimer(ctx);
        doc.removeEventListener('visibilitychange', onVisibility);
        doc.removeEventListener(TAB_CHANGE_EVENT, onTabChange);
        doc.removeEventListener(REFRESHED_EVENT, onRefreshed);
      },
    };
  }

  const api = { buildPaneUrl, nextDelay, isNearBottom, shouldSendOnKeydown, errorMessage, bind };
  root.QWPane = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    bind({ doc: document, win: root, timers: root });
  }
})(globalThis);
