(function (root) {
  const chat = root.QWChat ?? require('./chat.js');
  const session = root.QWSession ?? require('./session.js');
  const companion = root.QWCompanion ?? require('./companion.js');
  const BOX_SELECTOR = '[data-message-box]';
  const CARD_SELECTOR = '[data-companion-card]';
  const PARTS = ['form', 'name', 'select', 'input', 'send', 'status', 'chat', 'empty', 'noprojects', 'hint'];
  const LEADS_URL = '/api/leads';
  const LEADS_EVENT = 'qw:leads';
  const SENT_EVENT = 'qw:message-sent';
  const RECEIVER_KEY = 'qw_message_receiver';
  const DRAFT_KEY = 'qw_message_draft';
  const UNKNOWN_NAME = '—';
  const STOPPED = 'stopped';
  const COMPANION = 'companion';
  const LEAD_PREFIX = 'lead:';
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

  function absentCompanion(state) {
    const previous = state.receivers.find((receiver) => receiver.key === COMPANION);
    const blocked = state.companion === undefined ? 'lead_not_ready' : 'companion_off';
    return { key: COMPANION, name: previous?.name ?? UNKNOWN_NAME, href: '', blocked };
  }

  function offered(state, lang, hasDraft) {
    const head = state.companion ? [state.companion] : [];
    const receivers = [...head, ...leadReceivers(state.leads, lang)];
    if (!hasDraft || !state.selected || receivers.some((receiver) => receiver.key === state.selected)) return receivers;
    const gone = state.selected.startsWith(LEAD_PREFIX) ? goneReceiver(state, state.leads) : absentCompanion(state);
    return [gone, ...receivers];
  }

  function currentOf(state) {
    return state.receivers.find((receiver) => receiver.key === state.selected) ?? state.receivers[0] ?? null;
  }

  function statusOf(state, labels, current) {
    const blocked = current?.blocked ?? '';
    const isSentAndWorking = state.note === 'sent' && blocked !== WAITING;
    const isShownElsewhere = isSentAndWorking || Boolean(current?.isBusyShown);
    const code = state.error || (isShownElsewhere ? '' : blocked);
    if (code === WAITING) return labels['ws.message.waiting'];
    if (code) return chat.errorLabel(labels, code === 'signed_out' ? 'unauthorized' : code);
    return state.note ? labels[`ws.message.${state.note}`] : '';
  }

  function optionOf(doc, receiver) {
    const option = doc.createElement('option');
    option.value = receiver.key;
    option.textContent = receiver.name;
    return option;
  }

  function optionsOf(doc, receivers, groupLabel) {
    const isLead = (receiver) => receiver.key.startsWith(LEAD_PREFIX);
    const leads = receivers.filter(isLead).map((receiver) => optionOf(doc, receiver));
    const others = receivers.filter((receiver) => !isLead(receiver)).map((receiver) => optionOf(doc, receiver));
    if (others.length === 0 || leads.length === 0) return [...others, ...leads];
    const group = doc.createElement('optgroup');
    group.label = groupLabel;
    group.append(...leads);
    return [...others, group];
  }

  function renderPicker(doc, parts, receivers, current, groupLabel) {
    const several = receivers.length > 1;
    parts.name.hidden = several;
    parts.name.textContent = current?.name ?? '';
    parts.select.hidden = !several;
    const listed = JSON.stringify(receivers.map((receiver) => [receiver.key, receiver.name]));
    if (parts.listed !== listed) {
      parts.listed = listed;
      parts.select.replaceChildren(...optionsOf(doc, receivers, groupLabel));
    }
    parts.select.value = current?.key ?? '';
  }

  function renderWording(ctx, current) {
    const { parts, wording } = ctx;
    parts.hint.textContent = current?.hint ?? wording.hint;
    parts.input.placeholder = current?.placeholder ?? wording.placeholder;
    parts.input.setAttribute('aria-label', current?.inputLabel ?? wording.inputLabel);
  }

  function render(ctx) {
    const { state, parts, labels } = ctx;
    const current = currentOf(state);
    const known = state.projects !== null;
    const hasLead = state.receivers.some((receiver) => receiver.key.startsWith(LEAD_PREFIX));
    const appeared = parts.form.hidden && Boolean(current);
    parts.form.hidden = !current;
    parts.empty.hidden = !known || hasLead || state.projects === 0;
    parts.noprojects.hidden = !known || hasLead || state.projects > 0;
    renderPicker(ctx.doc, parts, state.receivers, current, ctx.labels['ws.talk.leads']);
    renderWording(ctx, current);
    parts.send.disabled = state.sending || !current || current.blocked !== '';
    parts.select.disabled = state.sending;
    parts.input.readOnly = state.sending;
    const status = statusOf(state, labels, current);
    parts.status.textContent = status;
    parts.status.hidden = status === '';
    const link = current?.blocked === WAITING ? current.href : state.sentHref;
    parts.chat.hidden = !link;
    parts.chat.href = link;
    if (appeared && parts.input.value !== '') chat.fitComposer(ctx.doc, parts.input);
  }

  function clearOutcome(state) {
    state.error = '';
    state.note = '';
    state.sentHref = '';
  }

  function select(ctx, key) {
    ctx.state.selected = key;
    ctx.state.isChosen = true;
    ctx.storage.setItem(RECEIVER_KEY, key);
    clearOutcome(ctx.state);
  }

  function keepDraft(ctx) {
    ctx.storage.setItem(DRAFT_KEY, ctx.parts.input.value);
  }

  function listenerOf({ box, doc }) {
    if (box.closest?.(CARD_SELECTOR)) return box;
    return doc.querySelector?.(CARD_SELECTOR) ?? box;
  }

  function accept(ctx, receiver) {
    ctx.parts.input.value = '';
    keepDraft(ctx);
    chat.fitComposer(ctx.doc, ctx.parts.input);
    ctx.state.note = 'sent';
    ctx.state.sentHref = receiver.href;
    ctx.state.sentKey = receiver.key;
    listenerOf(ctx).dispatchEvent(new ctx.CustomEvent(SENT_EVENT, { bubbles: true }));
  }

  async function handOver(ctx, receiver, text) {
    ctx.parts.input.value = '';
    keepDraft(ctx);
    chat.fitComposer(ctx.doc, ctx.parts.input);
    render(ctx);
    try {
      await receiver.send(text);
    } catch (error) {
      ctx.state.returned = text;
      giveBack(ctx);
      ctx.state.error = error.code ?? 'generic';
      render(ctx);
    }
  }

  function giveBack(ctx) {
    const { state, parts } = ctx;
    if (!state.returned || parts.input.value !== '') return;
    const text = state.returned;
    state.returned = '';
    fill(ctx, { receiver: COMPANION, text });
  }

  function checked(ctx, receiver) {
    const check = chat.validateDraft(ctx.parts.input.value);
    const isTooLong = check.reason === 'too_long' || (check.ok && Array.from(check.text).length > (receiver.limit ?? Infinity));
    if (check.ok && !isTooLong) return check.text;
    ctx.state.error = isTooLong ? (receiver.tooLong ?? 'text_too_long') : '';
    render(ctx);
    return null;
  }

  async function deliver(ctx) {
    const receiver = currentOf(ctx.state);
    if (!receiver || receiver.blocked || ctx.state.sending) return;
    const text = checked(ctx, receiver);
    if (text === null) return;
    clearOutcome(ctx.state);
    if (receiver.background) {
      await handOver(ctx, receiver, text);
      return;
    }
    ctx.state.sending = true;
    render(ctx);
    try {
      await receiver.send(text);
      accept(ctx, receiver);
    } catch (error) {
      ctx.state.error = error.code ?? 'generic';
    }
    ctx.state.sending = false;
    render(ctx);
  }

  function rebuild(ctx) {
    const { state, parts } = ctx;
    state.receivers = offered(state, ctx.doc.documentElement.lang, parts.input.value !== '');
    state.selected = currentOf(state)?.key ?? state.selected;
    if (state.note === 'sent' && state.selected !== state.sentKey) clearOutcome(state);
    render(ctx);
  }

  function setLeads(ctx, leads, projects) {
    const { state } = ctx;
    state.leads = leads;
    state.projects = projects ?? state.projects;
    if (state.error === 'network') state.error = '';
    rebuild(ctx);
    state.onLeads?.();
  }

  function setCompanion(ctx, companion) {
    const { state, parts } = ctx;
    const appeared = !state.companion && companion;
    state.companion = companion;
    if (appeared && !state.isChosen && parts.input.value === '') state.selected = COMPANION;
    rebuild(ctx);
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
      if (parts.select.value === COMPANION) giveBack(ctx);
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
    const stored = storage.getItem(RECEIVER_KEY);
    const state = { receivers: [], leads: [], companion: undefined, selected: stored ?? '', isChosen: Boolean(stored), projects: null, sending: false, returned: '', error: '', note: '', sentHref: '' };
    const wording = { hint: parts.hint.textContent, placeholder: parts.input.placeholder, inputLabel: parts.input.getAttribute('aria-label') };
    const ctx = { box, parts, storage, state, wording, doc: env.document, CustomEvent: env.CustomEvent, labels: JSON.parse(box.dataset.labels) };
    parts.input.value = storage.getItem(DRAFT_KEY) ?? '';
    state.note = parts.input.value === '' ? '' : 'kept';
    bindEvents(ctx);
    env.document.addEventListener(LEADS_EVENT, (event) => setLeads(ctx, event.detail));
    render(ctx);
    return {
      setLeads: (leads, projects) => setLeads(ctx, leads, projects),
      fill: (draft) => fill(ctx, draft),
      setCompanion: (companion) => setCompanion(ctx, companion),
      isWritingTo: (key) => currentOf(state)?.key === key && (parts.input.value !== '' || env.document.activeElement === parts.input),
      unsentText: () => parts.input.value,
      leadName: (id) => state.receivers.find((receiver) => receiver.key === `${LEAD_PREFIX}${id}` && !receiver.blocked.startsWith('not_found'))?.name ?? '',
      onLeads: (listener) => {
        state.onLeads = listener;
      },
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
