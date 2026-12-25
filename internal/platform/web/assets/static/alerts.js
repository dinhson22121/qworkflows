(() => {
  'use strict';

  const POLL_MS = 30000;
  const STREAM_THROTTLE_MS = 1000;
  const ENABLED_KEY = 'qw_alerts_enabled';
  const SEEN_KEY = 'qw_alerts_seen';
  const DEDUP_LOCK = 'qw_alerts_dedup';
  const SEEN_TTL_MS = 10 * 60 * 1000;
  const LEADS_URL = '/api/leads';
  const LEADS_EVENT = 'qw:leads';
  const BUDGET_URL = '/api/budget';
  const BUDGET_SEEN_KEY = 'qw_alerts_budget';
  const BUDGET_TIMEOUT_MS = 10000;
  const BADGE_ID = 'qw-chat-badge';
  const BUTTON_ID = 'qw-alerts-btn';
  const LABEL_ID = 'qw-alerts-label';
  const STATE_WAITING_APPROVAL = 'waiting_approval';
  const STATUS_RUNNING = 'running';
  const STATUS_FINISHED = 'finished';
  const PERMISSION_GRANTED = 'granted';

  function countWaitingApprovals(leads) {
    if (!Array.isArray(leads)) return 0;
    let total = 0;
    for (const lead of leads) {
      if (!lead || lead.state !== STATE_WAITING_APPROVAL) continue;
      const pending = Array.isArray(lead.pendingIds) ? lead.pendingIds.length : 0;
      total += pending > 0 ? pending : 1;
    }
    return total;
  }

  function stripTitleCount(title) {
    return String(title || '').replace(/^\(\d+\)\s+/, '');
  }

  function formatTabTitle(baseTitle, count) {
    const clean = stripTitleCount(baseTitle);
    return count > 0 ? '(' + count + ') ' + clean : clean;
  }

  function approvalItems(leads) {
    const map = new Map();
    if (!Array.isArray(leads)) return map;
    for (const lead of leads) {
      if (!lead || !lead.id || lead.state !== STATE_WAITING_APPROVAL) continue;
      const pending = Array.isArray(lead.pendingIds) && lead.pendingIds.length > 0
        ? lead.pendingIds
        : ['waiting'];
      for (const reqId of pending) {
        const key = 'approval:' + lead.id + ':' + reqId;
        map.set(key, {
          key,
          kind: 'approval',
          project: String(lead.project || '').trim(),
          agentType: 'lead',
          href: '/workspace?lead=' + encodeURIComponent(lead.id),
        });
      }
    }
    return map;
  }

  function publishLeads(doc, leads) {
    if (typeof doc.dispatchEvent !== 'function') return;
    doc.dispatchEvent(new CustomEvent(LEADS_EVENT, { detail: leads }));
  }

  function terminalStatusMap(terminal) {
    const map = new Map();
    if (!Array.isArray(terminal)) return map;
    for (const item of terminal) {
      if (!item || !item.id) continue;
      map.set(item.id, {
        id: item.id,
        status: String(item.status || ''),
        project: String(item.project || '').trim(),
        agentType: String(item.type || item.team || '').trim() || 'agent',
      });
    }
    return map;
  }

  function diffAlerts(prev, payload) {
    const leads = payload && Array.isArray(payload.leads) ? payload.leads : [];
    const terminal = payload && Array.isArray(payload.terminal) ? payload.terminal : [];
    const approvals = approvalItems(leads);
    const terminals = terminalStatusMap(terminal);
    const running = new Map();
    for (const [id, info] of terminals.entries()) {
      if (info.status === STATUS_RUNNING) running.set(id, info);
    }
    const next = {
      approvals: new Set(approvals.keys()),
      running,
    };
    if (!prev) {
      return { next, events: [] };
    }
    const events = [];
    for (const [key, item] of approvals.entries()) {
      if (!prev.approvals.has(key)) {
        events.push(item);
      }
    }
    for (const [id, before] of prev.running.entries()) {
      const nowItem = terminals.get(id);
      if (nowItem && nowItem.status === STATUS_FINISHED) {
        events.push({
          key: 'finished:' + id,
          kind: 'finished',
          project: nowItem.project || before.project,
          agentType: nowItem.agentType || before.agentType,
          href: '/agents/' + encodeURIComponent(id),
        });
      }
    }
    return { next, events };
  }

  function formatNotificationBody(ev) {
    const parts = [];
    if (ev && ev.project) parts.push(ev.project);
    if (ev && ev.agentType) parts.push(ev.agentType);
    return parts.join(' · ');
  }

  function shouldPoll(hidden, enabled, permission) {
    if (!hidden) return true;
    return Boolean(enabled) && permission === PERMISSION_GRANTED;
  }

  function buttonState(enabled, supported, permission) {
    if (!supported) return 'unsupported';
    if (permission === 'denied') return 'denied';
    if (enabled && permission === PERMISSION_GRANTED) return 'on';
    return 'off';
  }

  function readSeen(storage, now) {
    if (!storage) return {};
    try {
      const raw = storage.getItem(SEEN_KEY);
      const parsed = raw ? JSON.parse(raw) : {};
      const fresh = {};
      for (const [k, ts] of Object.entries(parsed)) {
        if (typeof ts === 'number' && now - ts < SEEN_TTL_MS) {
          fresh[k] = ts;
        }
      }
      return fresh;
    } catch {
      return {};
    }
  }

  function claimDedupKey(storage, key, now) {
    if (!storage || !key) return true;
    const seen = readSeen(storage, now);
    if (Object.prototype.hasOwnProperty.call(seen, key)) {
      return false;
    }
    seen[key] = now;
    try {
      storage.setItem(SEEN_KEY, JSON.stringify(seen));
    } catch {
      return true;
    }
    return true;
  }

  async function claimDedupKeyLocked(storage, key, nowFn, locks) {
    if (locks && typeof locks.request === 'function') {
      try {
        return await locks.request(DEDUP_LOCK, () => claimDedupKey(storage, key, nowFn()));
      } catch {
        return claimDedupKey(storage, key, nowFn());
      }
    }
    return claimDedupKey(storage, key, nowFn());
  }

  function readEnabled(storage) {
    if (!storage) return false;
    try {
      return storage.getItem(ENABLED_KEY) === '1';
    } catch {
      return false;
    }
  }

  function writeEnabled(storage, enabled) {
    if (!storage) return;
    try {
      storage.setItem(ENABLED_KEY, enabled ? '1' : '0');
    } catch {
      return;
    }
  }

  function openStorage(win) {
    try {
      return win.localStorage;
    } catch {
      return null;
    }
  }

  function readBudgetSeen(storage) {
    try {
      const parsed = JSON.parse(storage.getItem(BUDGET_SEEN_KEY) || '[]');
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }

  function claimBudgetNote(storage, key) {
    if (!storage) return true;
    const seen = readBudgetSeen(storage);
    if (seen.includes(key)) return false;
    const day = key.slice(0, key.indexOf(':') + 1);
    const today = seen.filter((other) => String(other).startsWith(day));
    try {
      storage.setItem(BUDGET_SEEN_KEY, JSON.stringify([...today, key]));
    } catch {
      return true;
    }
    return true;
  }

  async function claimBudgetNoteLocked(storage, key, locks) {
    if (locks && typeof locks.request === 'function') {
      try {
        return await locks.request(DEDUP_LOCK, () => claimBudgetNote(storage, key));
      } catch {
        return claimBudgetNote(storage, key);
      }
    }
    return claimBudgetNote(storage, key);
  }

  function createController(env) {
    const { win, doc, fetchFn, storage, NotificationCtor, nowFn, locks, stream } = env;
    const badge = doc.getElementById(BADGE_ID);
    const btn = doc.getElementById(BUTTON_ID);
    const label = doc.getElementById(LABEL_ID) || btn;
    const baseTitle = stripTitleCount(doc.title);
    const supported = typeof NotificationCtor === 'function';
    let enabled = readEnabled(storage);
    let snapshot = null;
    let inFlight = false;
    let queued = false;
    let timer = null;
    let streamTimer = null;
    let lastStreamPollAt = -Infinity;
    let lastBudgetAt = -Infinity;

    function permission() {
      return supported ? NotificationCtor.permission : 'unsupported';
    }

    function renderButton() {
      if (!btn) return;
      const state = buttonState(enabled, supported, permission());
      const map = {
        on: btn.dataset.labelOn,
        off: btn.dataset.labelOff,
        denied: btn.dataset.labelDenied,
        unsupported: btn.dataset.labelUnsupported,
      };
      label.textContent = map[state];
      btn.title = map[state];
      btn.setAttribute('aria-pressed', state === 'on' ? 'true' : 'false');
      btn.disabled = state === 'denied' || state === 'unsupported';
    }

    function renderCount(count) {
      doc.title = formatTabTitle(baseTitle, count);
      if (!badge) return;
      if (count > 0) {
        badge.textContent = String(count);
        badge.hidden = false;
      } else {
        badge.textContent = '';
        badge.hidden = true;
      }
    }

    async function notify(ev) {
      if (!canNotify()) return;
      if (!(await claimDedupKeyLocked(storage, ev.key, nowFn, locks))) return;
      const title = ev.kind === 'approval'
        ? btn.dataset.titleApproval
        : btn.dataset.titleFinished;
      show(title, formatNotificationBody(ev), ev.key, ev.href);
    }

    function canNotify() {
      return Boolean(btn) && supported && enabled && permission() === PERMISSION_GRANTED;
    }

    function show(title, body, tag, href) {
      const note = new NotificationCtor(title, { body, tag });
      note.onclick = () => {
        if (typeof win.focus === 'function') win.focus();
        if (win.location && href) win.location.href = href;
      };
    }

    async function pollBudget() {
      if (!canNotify() || nowFn() - lastBudgetAt < POLL_MS) return;
      lastBudgetAt = nowFn();
      const res = await fetchFn(BUDGET_URL, {
        headers: { Accept: 'application/json' },
        signal: AbortSignal.timeout(BUDGET_TIMEOUT_MS),
      });
      if (!res || !res.ok) return;
      const { notes } = await res.json();
      for (const note of notes ?? []) {
        if (await claimBudgetNoteLocked(storage, note.key, locks)) {
          show(note.title, note.body, 'budget:' + note.key, '/');
        }
      }
    }

    async function poll() {
      if (inFlight) {
        queued = true;
        return;
      }
      if (!shouldPoll(Boolean(doc.hidden), enabled, permission())) return;
      inFlight = true;
      try {
        const res = await fetchFn(LEADS_URL, { headers: { Accept: 'application/json' } });
        if (!res || !res.ok) return;
        const payload = await res.json();
        renderCount(countWaitingApprovals(payload.leads));
        publishLeads(doc, payload.leads);
        const { next, events } = diffAlerts(snapshot, payload);
        snapshot = next;
        for (const ev of events) {
          await notify(ev);
        }
        await pollBudget();
      } catch {
        return;
      } finally {
        inFlight = false;
        if (queued) {
          queued = false;
          poll();
        }
      }
    }

    async function toggle() {
      if (!supported) {
        renderButton();
        return;
      }
      if (enabled && permission() === PERMISSION_GRANTED) {
        enabled = false;
        writeEnabled(storage, false);
        renderButton();
        return;
      }
      let perm = permission();
      if (perm === 'default' && typeof NotificationCtor.requestPermission === 'function') {
        perm = await NotificationCtor.requestPermission();
      }
      if (perm === PERMISSION_GRANTED) {
        enabled = true;
        writeEnabled(storage, true);
      } else {
        enabled = false;
        writeEnabled(storage, false);
      }
      renderButton();
    }

    function onAgentChanged() {
      const now = nowFn();
      const wait = Math.max(0, lastStreamPollAt + STREAM_THROTTLE_MS - now);
      if (wait === 0) {
        lastStreamPollAt = now;
        poll();
        return;
      }
      if (streamTimer === null && typeof win.setTimeout === 'function') {
        streamTimer = win.setTimeout(() => {
          streamTimer = null;
          lastStreamPollAt = nowFn();
          poll();
        }, wait);
      }
    }

    function start() {
      renderButton();
      if (btn) btn.addEventListener('click', toggle);
      doc.addEventListener('visibilitychange', () => {
        if (!doc.hidden) poll();
      });
      win.addEventListener('storage', (e) => {
        if (e && e.key === ENABLED_KEY) {
          enabled = readEnabled(storage);
          renderButton();
        }
      });
      if (stream && typeof stream.addEventListener === 'function') {
        stream.addEventListener('agent_changed', onAgentChanged);
        stream.addEventListener('leads_changed', () => poll());
        stream.addEventListener('open', () => poll());
      }
      poll();
      timer = win.setInterval(poll, POLL_MS);
    }

    function stop() {
      if (timer != null) win.clearInterval(timer);
      if (streamTimer != null && typeof win.clearTimeout === 'function') {
        win.clearTimeout(streamTimer);
        streamTimer = null;
      }
      if (stream && typeof stream.close === 'function') {
        stream.close();
      }
    }

    return { start, stop, poll, toggle, renderButton };
  }

  const exported = {
    POLL_MS,
    countWaitingApprovals,
    formatTabTitle,
    diffAlerts,
    formatNotificationBody,
    shouldPoll,
    buttonState,
    claimDedupKey,
    createController,
  };

  if (typeof module !== 'undefined' && module.exports) {
    module.exports = exported;
  }

  if (typeof document !== 'undefined' && typeof window !== 'undefined' && document.getElementById(BUTTON_ID)) {
    const ctrl = createController({
      win: window,
      doc: document,
      fetchFn: window.fetch.bind(window),
      storage: openStorage(window),
      NotificationCtor: typeof window.Notification === 'function' ? window.Notification : undefined,
      nowFn: Date.now,
      locks: typeof navigator !== 'undefined' ? navigator.locks : undefined,
      stream: typeof globalThis.QWStream !== 'undefined' ? globalThis.QWStream.shared() : undefined,
    });
    ctrl.start();
  }
})();
