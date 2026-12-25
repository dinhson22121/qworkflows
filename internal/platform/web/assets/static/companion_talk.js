(function (root) {
  const session = root.QWSession ?? require('./session.js');
  const typing = root.QWTyping ?? require('./typing.js');
  const STATE_URL = '/api/companion?watch=1';
  const TALK_URL = '/api/companion/talk';
  const RECEIVER_KEY = 'companion';
  const SEEN_KEY = 'qw_companion_notice';
  const DISMISSED_KEY = 'qw_companion_dismissed';
  const PARTS = ['stage', 'bubble', 'question', 'answer', 'quiet', 'announce', 'toggle', 'list', 'draft', 'draft-name', 'draft-text', 'draft-use', 'draft-dismiss', 'tokens', 'limit'];
  const POLL_MS = 30000;
  const TURN_TIMEOUT_MS = 70000;
  const TYPE_TICK_MS = 30;
  const THINK_REPEAT_MS = 7500;
  const READ_MS_PER_CHAR = 60;
  const MIN_READ_MS = 6000;
  const FRESH_NOTICE_MS = 600000;
  const MAX_MESSAGE_RUNES = 2000;
  const TALKING_CLASS = 'is-talking';
  const TOO_LONG = 'companion_text_too_long';

  function failure(code) {
    return Object.assign(new Error(code), { code });
  }

  async function request(env, url, init) {
    let response;
    try {
      response = await session.fetchWithTimeout(env.fetch, url, { credentials: 'same-origin', ...init }, env, TURN_TIMEOUT_MS);
    } catch {
      throw failure('network');
    }
    if (session.redirectIfSignedOut(response, env)) throw failure('signed_out');
    const body = await response.json().catch(() => ({}));
    if (!response.ok) throw failure(body.error === 'text_too_long' ? TOO_LONG : body.error ?? 'generic');
    return body;
  }

  function emit(ctx, type, detail) {
    ctx.card.dispatchEvent(new ctx.env.CustomEvent(type, { detail }));
  }

  function gesture(ctx, name, mood) {
    emit(ctx, 'qw:companion-gesture', { gesture: name, mood });
  }

  function showBubble(ctx, visible) {
    ctx.parts.bubble.hidden = !visible;
    ctx.parts.stage.classList.toggle(TALKING_CLASS, visible);
  }

  function stopTimers(ctx) {
    const { env, state } = ctx;
    env.clearTimeout(state.typeTimer);
    env.clearTimeout(state.holdTimer);
    env.clearTimeout(state.thinkTimer);
    state.expired = false;
  }

  function closeBubble(ctx) {
    stopTimers(ctx);
    ctx.state.held = false;
    emit(ctx, 'qw:companion-talk', false);
    showBubble(ctx, false);
    showNotice(ctx);
  }

  function hold(ctx, text) {
    emit(ctx, 'qw:companion-talk', false);
    ctx.state.holdTimer = ctx.env.setTimeout(() => {
      if (ctx.state.held) ctx.state.expired = true;
      else closeBubble(ctx);
    }, Math.max(MIN_READ_MS, Array.from(text).length * READ_MS_PER_CHAR));
  }

  function typeOut(ctx, text, shown) {
    const next = typing.nextChunk(text, shown, Math.random);
    ctx.parts.answer.textContent = text.slice(0, next);
    if (!typing.isTyping(next, text.length)) {
      hold(ctx, text);
      return;
    }
    ctx.state.typeTimer = ctx.env.setTimeout(() => typeOut(ctx, text, next), TYPE_TICK_MS);
  }

  function say(ctx, question, text) {
    const { parts, env } = ctx;
    stopTimers(ctx);
    parts.question.textContent = question;
    parts.question.hidden = question === '';
    parts.quiet.hidden = true;
    parts.announce.textContent = text;
    showBubble(ctx, true);
    emit(ctx, 'qw:companion-talk', true);
    if (!env.reducedMotion()) {
      typeOut(ctx, text, 0);
      return;
    }
    parts.answer.textContent = text;
    hold(ctx, text);
  }

  function keepThinking(ctx) {
    gesture(ctx, 'think', 'focused');
    ctx.state.thinkTimer = ctx.env.setTimeout(() => keepThinking(ctx), THINK_REPEAT_MS);
  }

  function setThinking(ctx, thinking) {
    ctx.state.thinking = thinking;
    offer(ctx);
  }

  function think(ctx, question) {
    const { parts } = ctx;
    stopTimers(ctx);
    parts.question.textContent = question;
    parts.question.hidden = false;
    parts.answer.textContent = '';
    parts.announce.textContent = '';
    parts.quiet.hidden = false;
    showBubble(ctx, true);
    setThinking(ctx, true);
    keepThinking(ctx);
  }

  async function ask(ctx, text) {
    think(ctx, text);
    let reply;
    try {
      const body = JSON.stringify({ message: text });
      reply = await request(ctx.env, TALK_URL, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
    } catch (error) {
      setThinking(ctx, false);
      closeBubble(ctx);
      poll(ctx);
      throw error;
    }
    setThinking(ctx, false);
    say(ctx, text, reply.text ?? '');
    gesture(ctx, reply.gesture, reply.mood);
    if (reply.draft) {
      ctx.env.localStorage.setItem(DISMISSED_KEY, '');
      offerDraft(ctx, reply.draft);
    }
    poll(ctx);
  }

  function receiverOf(ctx) {
    const { labels, state } = ctx;
    return {
      key: RECEIVER_KEY,
      name: labels['ws.talk.name'],
      href: '',
      hint: labels['ws.talk.hint'],
      placeholder: labels['ws.talk.placeholder'],
      inputLabel: labels['ws.talk.input'],
      limit: MAX_MESSAGE_RUNES,
      tooLong: TOO_LONG,
      background: true,
      isBusyShown: state.thinking,
      blocked: state.thinking ? 'companion_busy' : '',
      send: (text) => ask(ctx, text),
    };
  }

  function offer(ctx) {
    ctx.box.setCompanion(ctx.state.on ? receiverOf(ctx) : null);
  }

  function showNotice(ctx) {
    const { env, state, parts, box } = ctx;
    const notice = state.lines.findLast((line) => line.role === 'notice');
    const at = notice ? Date.parse(notice.at) : 0;
    if (!at || at <= Number(env.localStorage.getItem(SEEN_KEY) ?? 0)) return;
    const isFresh = env.now() - at <= FRESH_NOTICE_MS;
    if (isFresh && (!parts.bubble.hidden || box.isWritingTo(RECEIVER_KEY) || env.document.hidden)) return;
    env.localStorage.setItem(SEEN_KEY, String(at));
    if (!isFresh) return;
    say(ctx, '', notice.text);
    gesture(ctx, notice.gesture, notice.mood);
  }

  function renderTokens(ctx, used, limit) {
    const { parts, labels, env } = ctx;
    const format = new Intl.NumberFormat(env.document.documentElement.lang || undefined);
    parts.tokens.hidden = false;
    parts.tokens.textContent = `${labels['ws.talk.tokens']} ${format.format(used)} / ${format.format(limit)}`;
    parts.limit.hidden = !(limit > 0 && used >= limit);
  }

  function lineItem(ctx, line) {
    const { env, labels } = ctx;
    const names = { owner: labels['ws.talk.you'], companion: labels['ws.talk.name'], notice: labels['ws.talk.notice'] };
    const item = env.document.createElement('li');
    const who = env.document.createElement('strong');
    const text = env.document.createElement('span');
    who.textContent = names[line.role] ?? labels['ws.talk.name'];
    text.textContent = line.text;
    item.append(who, text);
    return item;
  }

  function renderLines(ctx) {
    const { parts, state } = ctx;
    const listed = JSON.stringify(state.lines.map((line) => [line.role, line.at, line.text]));
    parts.toggle.hidden = state.lines.length === 0;
    if (state.listed === listed) return;
    state.listed = listed;
    parts.list.replaceChildren(...state.lines.map((line) => lineItem(ctx, line)));
    parts.list.scrollTop = parts.list.scrollHeight;
  }

  function draftKey(draft) {
    return `${draft.lead_id}\n${draft.text}`;
  }

  function renderDraft(ctx) {
    const { parts, state, labels, box, env } = ctx;
    const { draft } = state;
    const isGone = !draft || env.localStorage.getItem(DISMISSED_KEY) === draftKey(draft);
    parts.draft.hidden = isGone;
    if (isGone) return;
    const name = box.leadName(draft.lead_id);
    parts['draft-name'].textContent = name || labels['ws.talk.unknown_lead'];
    parts['draft-text'].textContent = draft.text;
    const action = state.confirming ? 'replace' : 'use';
    parts['draft-use'].textContent = labels[`ws.talk.${name ? action : 'copy'}`];
  }

  function offerDraft(ctx, draft) {
    if (!ctx.state.draft || draftKey(ctx.state.draft) !== draftKey(draft)) {
      ctx.state.draft = draft;
      ctx.state.confirming = false;
    }
    renderDraft(ctx);
  }

  function dismissDraft(ctx) {
    if (!ctx.state.draft) return;
    ctx.env.localStorage.setItem(DISMISSED_KEY, draftKey(ctx.state.draft));
    renderDraft(ctx);
  }

  async function useDraft(ctx) {
    const { state, box, env, labels, parts } = ctx;
    const { draft } = state;
    if (!box.leadName(draft.lead_id)) {
      try {
        await env.navigator.clipboard.writeText(draft.text);
        parts['draft-use'].textContent = labels['ws.talk.copied'];
      } catch {
        parts['draft-use'].textContent = labels['ws.talk.copy'];
      }
      return;
    }
    const unsent = box.unsentText();
    if (unsent !== '' && unsent !== draft.text && !state.confirming) {
      state.confirming = true;
      renderDraft(ctx);
      return;
    }
    box.fill({ receiver: `lead:${draft.lead_id}`, text: draft.text });
    dismissDraft(ctx);
  }

  function hideAll(ctx) {
    ['toggle', 'list', 'draft', 'tokens', 'limit'].forEach((name) => {
      ctx.parts[name].hidden = true;
    });
    stopTimers(ctx);
    showBubble(ctx, false);
  }

  function apply(ctx, data) {
    ctx.state.on = data.on === true;
    offer(ctx);
    if (!ctx.state.on) {
      hideAll(ctx);
      return;
    }
    ctx.state.lines = data.lines ?? [];
    renderTokens(ctx, data.tokens_used, data.tokens_limit);
    renderLines(ctx);
    const drafted = ctx.state.lines.findLast((line) => line.draft);
    if (drafted) offerDraft(ctx, drafted.draft);
    showNotice(ctx);
  }

  async function poll(ctx) {
    if (ctx.env.document.hidden) return;
    try {
      apply(ctx, await request(ctx.env, STATE_URL, { headers: { Accept: 'application/json' } }));
    } catch {
      return;
    }
  }

  function schedule(ctx) {
    ctx.env.clearTimeout(ctx.state.pollTimer);
    ctx.state.pollTimer = ctx.env.setTimeout(() => {
      schedule(ctx);
      poll(ctx);
    }, POLL_MS);
  }

  function bindBubble(ctx) {
    const { bubble } = ctx.parts;
    const point = () => {
      ctx.state.held = true;
    };
    const leave = () => {
      ctx.state.held = false;
      if (ctx.state.expired) closeBubble(ctx);
    };
    bubble.addEventListener('mouseenter', point);
    bubble.addEventListener('focusin', point);
    bubble.addEventListener('mouseleave', leave);
    bubble.addEventListener('focusout', leave);
  }

  function bindControls(ctx) {
    const { parts, env } = ctx;
    parts.toggle.addEventListener('click', () => {
      parts.list.hidden = !parts.list.hidden;
      parts.toggle.setAttribute('aria-expanded', String(!parts.list.hidden));
      parts.list.scrollTop = parts.list.scrollHeight;
    });
    parts['draft-use'].addEventListener('click', () => useDraft(ctx));
    parts['draft-dismiss'].addEventListener('click', () => dismissDraft(ctx));
    ctx.box.onLeads(() => renderDraft(ctx));
    env.document.addEventListener('visibilitychange', () => {
      if (env.document.hidden) return;
      schedule(ctx);
      poll(ctx);
    });
  }

  function bind(env, box, card, labels, panel = card) {
    const find = (selector) => card.querySelector(selector) ?? panel.querySelector(selector);
    const parts = Object.fromEntries(PARTS.map((part) => [part, find(`[data-talk-${part}]`)]));
    const state = { on: false, thinking: false, lines: [], listed: '', draft: null, confirming: false, held: false, expired: false };
    const ctx = { env, box, card, labels, parts, state };
    bindBubble(ctx);
    bindControls(ctx);
    schedule(ctx);
    poll(ctx);
    return { poll: () => poll(ctx) };
  }

  function pageEnv(win) {
    const companion = win.QWCompanion;
    return {
      document: win.document,
      location: win.location,
      navigator: win.navigator,
      CustomEvent: win.CustomEvent,
      localStorage: companion.safeStorage(() => win.localStorage),
      fetch: win.fetch.bind(win),
      setTimeout: win.setTimeout.bind(win),
      clearTimeout: win.clearTimeout.bind(win),
      now: Date.now,
      reducedMotion: () => typing.prefersReducedMotion(win),
    };
  }

  const api = { bind };
  root.QWCompanionTalk = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    const box = root.QWLeadMessage?.box;
    const node = document.querySelector('[data-message-box]');
    const card = node?.closest('[data-companion-card]') ?? document.querySelector('[data-companion-card]');
    if (box && card) bind(pageEnv(root), box, card, JSON.parse(node.dataset.labels), node);
  }
})(globalThis);
