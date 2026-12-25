(function (root) {
  const chat = root.QWChat ?? require('./chat.js');
  const session = root.QWSession ?? require('./session.js');
  const companion = root.QWCompanion ?? require('./companion.js');
  const BOX_SELECTOR = '[data-message-box]';
  const PARTS = ['form', 'name', 'select', 'input', 'send', 'status', 'chat', 'empty', 'noprojects'];
  const LEADS_URL = '/api/leads';
  const LEADS_EVENT = 'qw:leads';
  const SENT_EVENT = 'qw:message-sent';
  const RECEIVER_KEY = 'qw_message_receiver';
  const DRAFT_KEY = 'qw_message_draft';
  const UNKNOWN_NAME = '—';
  const STOPPED = 'stopped';
  const WAITING = 'waiting';
  const BLOCKED_BY_STATE = Object.freeze({
    starting: 'lead_not_ready',
    busy: 'lead_busy',
    waiting_approval: WAITING,
    [STOPPED]: 'session_stopped',
  });

  function leadName(lead) {
    return `${lead.title || lead.project} · ${lead.model}`;
  }

  function leadReceiver(lead, name = leadName(lead)) {
    const id = encodeURIComponent(lead.id);
    return {
      key: `lead:${lead.id}`,
      name,
      href: `/chat?lead=${id}`,
      blocked: BLOCKED_BY_STATE[lead.state] ?? '',
      send: (text) => chat.postJson(`${LEADS_URL}/${id}/messages`, { text }),
    };
  }

  function leadReceivers(leads, lang) {
    const live = leads.filter((lead) => lead.state !== STOPPED);
    const names = live.map(leadName);
    return live.map((lead, i) => {
      const isTwin = names.indexOf(names[i]) !== names.lastIndexOf(names[i]);
      return leadReceiver(lead, isTwin ? `${names[i]} · ${chat.formatStarted(lead.startedAt, lang)}` : names[i]);
    });
  }

  function goneReceiver(state, leads) {
    const previous = state.receivers.find((receiver) => receiver.key === state.selected)
      ?? { key: state.selected, name: UNKNOWN_NAME, href: '' };
    const stopped = leads.some((lead) => `lead:${lead.id}` === previous.key);
    return { ...previous, blocked: stopped ? BLOCKED_BY_STATE[STOPPED] : 'not_found' };
  }

  function offered(state, leads, lang, hasDraft) {
    const receivers = leadReceivers(leads, lang);
    if (!hasDraft || !state.selected || receivers.some((receiver) => receiver.key === state.selected)) return receivers;
    return [goneReceiver(state, leads), ...receivers];
  }

  function currentOf(state) {
    return state.receivers.find((receiver) => receiver.key === state.selected) ?? state.receivers[0] ?? null;
  }

  function statusOf(state, labels, current) {
    const blocked = current?.blocked ?? '';
    const isSentAndWorking = state.note === 'sent' && blocked !== WAITING;
    const code = state.error || (isSentAndWorking ? '' : blocked);
    if (code === WAITING) return labels['ws.message.waiting'];
    if (code) return chat.errorLabel(labels, code === 'signed_out' ? 'unauthorized' : code);
    return state.note ? labels[`ws.message.${state.note}`] : '';
  }

  function renderPicker(doc, parts, receivers, current) {
    const several = receivers.length > 1;
    parts.name.hidden = several;
    parts.name.textContent = current?.name ?? '';
    parts.select.hidden = !several;
    const listed = JSON.stringify(receivers.map((receiver) => [receiver.key, receiver.name]));
    if (parts.listed !== listed) {
      parts.listed = listed;
      parts.select.replaceChildren(...receivers.map((receiver) => {
        const option = doc.createElement('option');
        option.value = receiver.key;
        option.textContent = receiver.name;
        return option;
      }));
    }
    parts.select.value = current?.key ?? '';
  }

  function render(ctx) {
    const { state, parts, labels } = ctx;
    const current = currentOf(state);
    const known = state.projects !== null;
    parts.form.hidden = !current;
    parts.empty.hidden = !known || Boolean(current) || state.projects === 0;
    parts.noprojects.hidden = !known || Boolean(current) || state.projects > 0;
    renderPicker(ctx.doc, parts, state.receivers, current);
    parts.send.disabled = state.sending || !current || current.blocked !== '';
    parts.select.disabled = state.sending;
    parts.input.readOnly = state.sending;
    const status = statusOf(state, labels, current);
    parts.status.textContent = status;
    parts.status.hidden = status === '';
    const link = current?.blocked === WAITING ? current.href : state.sentHref;
    parts.chat.hidden = !link;
    parts.chat.href = link;
  }

  function clearOutcome(state) {
    state.error = '';
    state.note = '';
    state.sentHref = '';
  }

  function select(ctx, key) {
    ctx.state.selected = key;
    ctx.storage.setItem(RECEIVER_KEY, key);
    clearOutcome(ctx.state);
  }

  function keepDraft(ctx) {
    ctx.storage.setItem(DRAFT_KEY, ctx.parts.input.value);
  }

  function accept(ctx, receiver) {
    ctx.parts.input.value = '';
    keepDraft(ctx);
    chat.fitComposer(ctx.doc, ctx.parts.input);
    ctx.state.note = 'sent';
    ctx.state.sentHref = receiver.href;
    ctx.box.dispatchEvent(new ctx.CustomEvent(SENT_EVENT, { bubbles: true }));
  }

  async function deliver(ctx) {
    const receiver = currentOf(ctx.state);
    if (!receiver || receiver.blocked || ctx.state.sending) return;
    const check = chat.validateDraft(ctx.parts.input.value);
    if (!check.ok) {
      ctx.state.error = check.reason === 'too_long' ? 'text_too_long' : '';
      render(ctx);
      return;
    }
    clearOutcome(ctx.state);
    ctx.state.sending = true;
    render(ctx);
    try {
      await receiver.send(check.text);
      accept(ctx, receiver);
    } catch (error) {
      ctx.state.error = error.code ?? 'generic';
    }
    ctx.state.sending = false;
    render(ctx);
  }

  function setLeads(ctx, leads, projects) {
    const { state, parts } = ctx;
    state.receivers = offered(state, leads, ctx.doc.documentElement.lang, parts.input.value !== '');
    state.selected = currentOf(state)?.key ?? state.selected;
    state.projects = projects ?? state.projects ?? 1;
    if (state.error === 'network') state.error = '';
    render(ctx);
  }

  function fill(ctx, { receiver, text }) {
    if (receiver) select(ctx, receiver);
    ctx.parts.input.value = text;
    keepDraft(ctx);
    chat.fitComposer(ctx.doc, ctx.parts.input);
    render(ctx);
  }

  function bindEvents(ctx) {
    const { parts, state } = ctx;
    chat.bindComposeInput(ctx.doc, parts.input, () => deliver(ctx));
    parts.send.addEventListener('click', () => deliver(ctx));
    parts.select.addEventListener('change', () => {
      select(ctx, parts.select.value);
      render(ctx);
    });
    parts.input.addEventListener('input', () => {
      keepDraft(ctx);
      if (!state.error && !state.note) return;
      clearOutcome(state);
      render(ctx);
    });
  }

  function bindBox(env, box) {
    const parts = Object.fromEntries(PARTS.map((part) => [part, box.querySelector(`[data-message-${part}]`)]));
    const storage = companion.safeStorage(() => env.sessionStorage);
    const state = { receivers: [], selected: storage.getItem(RECEIVER_KEY) ?? '', projects: null, sending: false, error: '', note: '', sentHref: '' };
    const ctx = { box, parts, storage, state, doc: env.document, CustomEvent: env.CustomEvent, labels: JSON.parse(box.dataset.labels) };
    parts.input.value = storage.getItem(DRAFT_KEY) ?? '';
    state.note = parts.input.value === '' ? '' : 'kept';
    bindEvents(ctx);
    env.document.addEventListener(LEADS_EVENT, (event) => setLeads(ctx, event.detail));
    render(ctx);
    return {
      setLeads: (leads, projects) => setLeads(ctx, leads, projects),
      fill: (draft) => fill(ctx, draft),
      fail: (code) => {
        state.error = code;
        render(ctx);
      },
    };
  }

  async function load(win, box) {
    try {
      const response = await session.fetchWithTimeout(win.fetch.bind(win), LEADS_URL, { credentials: 'same-origin' });
      if (session.redirectIfSignedOut(response, win)) return;
      if (!response.ok) throw new Error(`leads failed: ${response.status}`);
      const payload = await response.json();
      box.setLeads(payload.leads, payload.projects.length);
    } catch {
      box.fail('network');
    }
  }

  const api = { leadReceiver, bindBox, load };
  root.QWLeadMessage = api;
  if (typeof module !== 'undefined') {
    module.exports = api;
  } else if (typeof document !== 'undefined') {
    const node = document.querySelector(BOX_SELECTOR);
    if (node) {
      api.box = bindBox({ document, CustomEvent: root.CustomEvent, get sessionStorage() { return root.sessionStorage; } }, node);
      load(root, api.box);
    }
  }
})(globalThis);
