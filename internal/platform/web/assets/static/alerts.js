(() => {
  'use strict';

  const POLL_MS = 5000;
  const ENABLED_KEY = 'qw_alerts_enabled';
  const SEEN_KEY = 'qw_alerts_seen';
  const SEEN_TTL_MS = 10 * 60 * 1000;

  function countWaitingApprovals(leads) {
    if (!Array.isArray(leads)) return 0;
    let total = 0;
    for (const lead of leads) {
      if (!lead || lead.state !== 'waiting_approval') continue;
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
      if (!lead || !lead.id || lead.state !== 'waiting_approval') continue;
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
          href: '/chat?lead=' + encodeURIComponent(lead.id),
        });
      }
    }
    return map;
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
      if (info.status === 'running') running.set(id, info);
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
      if (nowItem && nowItem.status === 'finished') {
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
    return Boolean(enabled) && permission === 'granted';
  }

  function buttonState(enabled, supported, permission) {
    if (!supported) return 'unsupported';
    if (permission === 'denied') return 'denied';
    if (enabled && permission === 'granted') return 'on';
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

  function createController(env) {
    const { win, doc, fetchFn, storage, NotificationCtor, nowFn } = env;
    const badge = doc.getElementById('qw-chat-badge');
    const btn = doc.getElementById('qw-alerts-btn');
    const label = doc.getElementById('qw-alerts-label') || btn;
    const baseTitle = stripTitleCount(doc.title);
    const supported = typeof NotificationCtor === 'function';
    let enabled = readEnabled(storage);
    let snapshot = null;
    let inFlight = false;
    let timer = null;

    function permission() {
      return supported ? NotificationCtor.permission : 'unsupported';
    }

    function renderButton() {
      if (!btn) return;
      const state = buttonState(enabled, supported, permission());
      const map = {
        on: btn.dataset.labelOn || 'Alerts on',
        off: btn.dataset.labelOff || 'Alerts off',
        denied: btn.dataset.labelDenied || 'Alerts blocked',
        unsupported: btn.dataset.labelUnsupported || 'Alerts unavailable',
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

    function notify(ev) {
      if (!supported || !enabled || permission() !== 'granted') return;
      if (!claimDedupKey(storage, ev.key, nowFn())) return;
      const title = ev.kind === 'approval'
        ? (btn && btn.dataset.titleApproval) || 'Approval needed'
        : (btn && btn.dataset.titleFinished) || 'Agent finished';
      const note = new NotificationCtor(title, {
        body: formatNotificationBody(ev),
        tag: ev.key,
      });
      note.onclick = () => {
        if (typeof win.focus === 'function') win.focus();
        if (win.location && ev.href) win.location.href = ev.href;
      };
    }

    async function poll() {
      if (inFlight) return;
      if (!shouldPoll(Boolean(doc.hidden), enabled, permission())) return;
      inFlight = true;
      try {
        const res = await fetchFn('/api/leads', { headers: { Accept: 'application/json' } });
        if (!res || !res.ok) return;
        const payload = await res.json();
        renderCount(countWaitingApprovals(payload.leads));
        const { next, events } = diffAlerts(snapshot, payload);
        snapshot = next;
        for (const ev of events) {
          notify(ev);
        }
      } catch {
        return;
      } finally {
        inFlight = false;
      }
    }

    async function toggle() {
      if (!supported) {
        renderButton();
        return;
      }
      if (enabled && permission() === 'granted') {
        enabled = false;
        writeEnabled(storage, false);
        renderButton();
        return;
      }
      let perm = permission();
      if (perm === 'default' && typeof NotificationCtor.requestPermission === 'function') {
        perm = await NotificationCtor.requestPermission();
      }
      if (perm === 'granted') {
        enabled = true;
        writeEnabled(storage, true);
      } else {
        enabled = false;
        writeEnabled(storage, false);
      }
      renderButton();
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
      poll();
      timer = win.setInterval(poll, POLL_MS);
    }

    function stop() {
      if (timer != null) win.clearInterval(timer);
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

  globalThis.QWAlerts = exported;

  if (typeof document !== 'undefined' && typeof window !== 'undefined' && document.getElementById('qw-alerts-btn')) {
    const ctrl = createController({
      win: window,
      doc: document,
      fetchFn: window.fetch.bind(window),
      storage: window.localStorage,
      NotificationCtor: typeof window.Notification === 'function' ? window.Notification : undefined,
      nowFn: Date.now,
    });
    ctrl.start();
  }
})();
