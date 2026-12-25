import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import alerts from '../../internal/platform/web/assets/static/alerts.js';

const {
  POLL_MS,
  countWaitingApprovals,
  formatTabTitle,
  diffAlerts,
  formatNotificationBody,
  shouldPoll,
  buttonState,
  claimDedupKey,
  createController,
} = alerts;

function makeStorage() {
  const data = new Map();
  return {
    getItem(k) { return data.has(k) ? data.get(k) : null; },
    setItem(k, v) { data.set(k, String(v)); },
  };
}

describe('countWaitingApprovals and formatTabTitle', () => {
  it('counts waiting leads and pending request ids', () => {
    const leads = [
      { id: 'l1', state: 'idle', pendingIds: [] },
      { id: 'l2', state: 'waiting_approval', pendingIds: ['r1', 'r2'] },
      { id: 'l3', state: 'waiting_approval', pendingIds: [] },
    ];
    assert.equal(countWaitingApprovals(leads), 3);
  });

  it('prefixes tab title without stacking counts', () => {
    assert.equal(formatTabTitle('qworkflows — overview', 2), '(2) qworkflows — overview');
    assert.equal(formatTabTitle('(2) qworkflows — overview', 1), '(1) qworkflows — overview');
    assert.equal(formatTabTitle('(1) qworkflows — overview', 0), 'qworkflows — overview');
  });
});

describe('diffAlerts', () => {
  it('emits nothing on initial load and fires on new approval or agent finish', () => {
    const initial = {
      leads: [{ id: 'l1', project: 'alpha', state: 'waiting_approval', pendingIds: ['old-req'] }],
      terminal: [{ id: 'a1', project: 'beta', type: 'tdd-guide', status: 'running' }],
    };
    const first = diffAlerts(null, initial);
    assert.deepEqual(first.events, []);

    const second = diffAlerts(first.next, {
      leads: [
        { id: 'l1', project: 'alpha', state: 'waiting_approval', pendingIds: ['old-req', 'new-req'] },
      ],
      terminal: [
        { id: 'a1', project: 'beta', type: 'tdd-guide', status: 'finished' },
      ],
    });
    assert.equal(second.events.length, 2);
    assert.equal(second.events[0].kind, 'approval');
    assert.equal(second.events[0].href, '/workspace?lead=l1');
    assert.equal(formatNotificationBody(second.events[0]), 'alpha · lead');
    assert.equal(second.events[1].kind, 'finished');
    assert.equal(second.events[1].href, '/agents/a1');
    assert.equal(formatNotificationBody(second.events[1]), 'beta · tdd-guide');
  });
});

describe('shouldPoll and buttonState', () => {
  it('pauses when hidden unless alerts are enabled and granted', () => {
    assert.equal(shouldPoll(false, false, 'default'), true);
    assert.equal(shouldPoll(true, false, 'granted'), false);
    assert.equal(shouldPoll(true, true, 'denied'), false);
    assert.equal(shouldPoll(true, true, 'granted'), true);
  });

  it('reports denied and unsupported states cleanly', () => {
    assert.equal(buttonState(false, false, 'default'), 'unsupported');
    assert.equal(buttonState(true, true, 'denied'), 'denied');
    assert.equal(buttonState(true, true, 'granted'), 'on');
    assert.equal(buttonState(false, true, 'granted'), 'off');
  });
});

describe('claimDedupKey', () => {
  it('prevents duplicate notifications across tabs sharing localStorage', () => {
    const storage = makeStorage();
    assert.equal(claimDedupKey(storage, 'approval:l1:r1', 1000), true);
    assert.equal(claimDedupKey(storage, 'approval:l1:r1', 2000), false);
    assert.equal(claimDedupKey(storage, 'approval:l1:r1', 1000 + 11 * 60 * 1000), true);
  });
});

describe('createController', () => {
  it('requests permission only on click and updates badge, title, and notifications', async () => {
    let permissionRequested = 0;
    const notifications = [];
    function FakeNotification(title, opts) {
      this.title = title;
      this.opts = opts;
      this.onclick = null;
      notifications.push(this);
    }
    FakeNotification.permission = 'default';
    FakeNotification.requestPermission = async () => {
      permissionRequested++;
      FakeNotification.permission = 'granted';
      return 'granted';
    };

    const listeners = {};
    const badge = { textContent: '', hidden: true };
    const btn = {
      dataset: {
        labelOn: 'Alerts on',
        labelOff: 'Alerts off',
        labelDenied: 'Alerts blocked',
        labelUnsupported: 'Alerts unavailable',
        titleApproval: 'Approval needed',
        titleFinished: 'Agent finished',
      },
      textContent: '',
      disabled: false,
      attrs: {},
      setAttribute(k, v) { this.attrs[k] = v; },
      addEventListener(ev, fn) { listeners[ev] = fn; },
    };
    const doc = {
      title: 'qworkflows — overview',
      hidden: false,
      getElementById(id) {
        if (id === 'qw-chat-badge') return badge;
        if (id === 'qw-alerts-btn') return btn;
        return null;
      },
      addEventListener() {},
    };
    const win = {
      location: { href: '/' },
      focus() {},
      addEventListener() {},
      setInterval() { return 1; },
      clearInterval() {},
    };
    const storage = makeStorage();
    const responses = [
      { leads: [], terminal: [{ id: 'a1', project: 'demo', type: 'qa', status: 'running' }] },
      { leads: [{ id: 'l1', project: 'demo', state: 'waiting_approval', pendingIds: ['r1'] }], terminal: [{ id: 'a1', project: 'demo', type: 'qa', status: 'finished' }] },
    ];
    let idx = 0;
    const ctrl = createController({
      win,
      doc,
      storage,
      NotificationCtor: FakeNotification,
      nowFn: () => 5000,
      fetchFn: async (url) => (url === '/api/budget' ? { ok: false } : { ok: true, json: async () => responses[idx++] }),
    });

    ctrl.renderButton();
    assert.equal(permissionRequested, 0);
    await ctrl.poll();
    assert.equal(notifications.length, 0);

    await ctrl.toggle();
    assert.equal(permissionRequested, 1);
    assert.equal(btn.attrs['aria-pressed'], 'true');

    await ctrl.poll();
    assert.equal(badge.textContent, '1');
    assert.equal(badge.hidden, false);
    assert.equal(doc.title, '(1) qworkflows — overview');
    assert.equal(notifications.length, 2);
    assert.equal(notifications[0].title, 'Approval needed');
    assert.equal(notifications[0].opts.body, 'demo · lead');
    notifications[0].onclick();
    assert.equal(win.location.href, '/workspace?lead=l1');
  });

  it('uses Web Locks to deduplicate concurrent tabs sharing storage', async () => {
    const notifications = [];
    function FakeNotification(title, opts) {
      this.title = title;
      this.opts = opts;
      notifications.push(this);
    }
    FakeNotification.permission = 'granted';

    let lockCalls = 0;
    let tail = Promise.resolve();
    const fakeLocks = {
      request(_name, cb) {
        lockCalls++;
        const run = tail.then(() => cb());
        tail = run.catch(() => {});
        return run;
      },
    };

    const storage = makeStorage();
    storage.setItem('qw_alerts_enabled', '1');

    function makeTab(responses) {
      const btn = {
        dataset: { titleApproval: 'Approval needed', titleFinished: 'Agent finished' },
        textContent: '',
        setAttribute() {},
        addEventListener() {},
      };
      let idx = 0;
      return createController({
        win: { location: { href: '/' }, focus() {}, addEventListener() {}, setInterval() { return 1; }, clearInterval() {} },
        doc: { title: 'qworkflows', hidden: false, getElementById(id) { return id === 'qw-alerts-btn' ? btn : null; }, addEventListener() {} },
        storage,
        NotificationCtor: FakeNotification,
        nowFn: () => 5000,
        locks: fakeLocks,
        fetchFn: async (url) => (url === '/api/budget' ? { ok: false } : { ok: true, json: async () => responses[idx++] }),
      });
    }

    const initial = { leads: [], terminal: [{ id: 'a1', project: 'demo', type: 'qa', status: 'running' }] };
    const finished = { leads: [], terminal: [{ id: 'a1', project: 'demo', type: 'qa', status: 'finished' }] };
    const tab1 = makeTab([initial, finished]);
    const tab2 = makeTab([initial, finished]);

    await Promise.all([tab1.poll(), tab2.poll()]);
    await Promise.all([tab1.poll(), tab2.poll()]);

    assert.equal(lockCalls, 2);
    assert.equal(notifications.length, 1);
  });

  it('keeps existing localStorage deduplication when Web Locks are unavailable', async () => {
    const notifications = [];
    function FakeNotification(title, opts) {
      this.title = title;
      this.opts = opts;
      notifications.push(this);
    }
    FakeNotification.permission = 'granted';

    const storage = makeStorage();
    storage.setItem('qw_alerts_enabled', '1');
    const btn = {
      dataset: { titleApproval: 'Approval needed', titleFinished: 'Agent finished' },
      textContent: '',
      setAttribute() {},
      addEventListener() {},
    };
    const responses = [
      { leads: [], terminal: [{ id: 'a1', project: 'demo', type: 'qa', status: 'running' }] },
      { leads: [], terminal: [{ id: 'a1', project: 'demo', type: 'qa', status: 'finished' }] },
    ];
    let idx = 0;
    const ctrl = createController({
      win: { location: { href: '/' }, focus() {}, addEventListener() {}, setInterval() { return 1; }, clearInterval() {} },
      doc: { title: 'qworkflows', hidden: false, getElementById(id) { return id === 'qw-alerts-btn' ? btn : null; }, addEventListener() {} },
      storage,
      NotificationCtor: FakeNotification,
      nowFn: () => 5000,
      locks: undefined,
      fetchFn: async (url) => (url === '/api/budget' ? { ok: false } : { ok: true, json: async () => responses[idx++] }),
    });

    await ctrl.poll();
    await ctrl.poll();
    assert.equal(notifications.length, 1);
  });

  it('polls immediately on shared stream agent_changed throttled to 1s', async () => {
    const listeners = {};
    const stream = {
      addEventListener(type, fn) {
        (listeners[type] ??= []).push(fn);
      },
      emit(type) {
        for (const fn of listeners[type] ?? []) fn({ type });
      },
      close() {},
    };
    let clock = 1000;
    let fetches = 0;
    const timers = [];
    const btn = {
      dataset: { titleApproval: 'Approval needed', titleFinished: 'Agent finished' },
      textContent: '',
      setAttribute() {},
      addEventListener() {},
    };
    const ctrl = createController({
      win: {
        location: { href: '/' },
        focus() {},
        addEventListener() {},
        setInterval() { return 1; },
        clearInterval() {},
        setTimeout(fn, ms) { timers.push({ fn, ms }); return timers.length; },
        clearTimeout() {},
      },
      doc: { title: 'qworkflows', hidden: false, getElementById(id) { return id === 'qw-alerts-btn' ? btn : null; }, addEventListener() {} },
      storage: makeStorage(),
      NotificationCtor: undefined,
      nowFn: () => clock,
      stream,
      fetchFn: async () => {
        fetches += 1;
        return { ok: true, json: async () => ({ leads: [], terminal: [] }) };
      },
    });

    ctrl.start();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 1);

    clock = 1500;
    stream.emit('agent_changed');
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 2);

    clock = 1800;
    stream.emit('agent_changed');
    assert.equal(fetches, 2);
    assert.equal(timers.length, 1);
    assert.equal(timers[0].ms, 700);

    clock = 2500;
    timers[0].fn();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(fetches, 3);

    ctrl.stop();
  });
});

describe('leads_changed and stream reconnect polling', () => {
  const settle = () => new Promise((resolve) => setImmediate(resolve));
  const okResponse = () => ({ ok: true, json: async () => ({ leads: [], terminal: [] }) });

  function makeStream() {
    const listeners = {};
    return {
      addEventListener(type, fn) {
        (listeners[type] ??= []).push(fn);
      },
      emit(type) {
        for (const fn of listeners[type] ?? []) fn({ type });
      },
      close() {},
    };
  }

  function makeController(stream, fetchFn, events = []) {
    const btn = { dataset: {}, textContent: '', setAttribute() {}, addEventListener() {} };
    return createController({
      win: { location: { href: '/' }, focus() {}, addEventListener() {}, setInterval() { return 1; }, clearInterval() {} },
      doc: {
        title: 'qworkflows',
        hidden: false,
        getElementById(id) { return id === 'qw-alerts-btn' ? btn : null; },
        addEventListener() {},
        dispatchEvent(event) { events.push(event); },
      },
      storage: makeStorage(),
      NotificationCtor: undefined,
      nowFn: () => 1000,
      stream,
      fetchFn,
    });
  }

  it('publishes the fetched leads as a qw:leads event', async () => {
    const stream = makeStream();
    const events = [];
    const leads = [{ id: 'l1', project: 'demo', state: 'idle', pendingIds: [] }];
    const ctrl = makeController(stream, async () => ({ ok: true, json: async () => ({ leads, terminal: [] }) }), events);

    ctrl.start();
    await settle();

    assert.equal(events.length, 1);
    assert.equal(events[0].type, 'qw:leads');
    assert.deepEqual(events[0].detail, leads);
    ctrl.stop();
  });

  it('keeps the timed poll at 30 seconds', () => {
    assert.equal(POLL_MS, 30000);
  });

  it('fetches leads immediately when leads_changed arrives', async () => {
    const stream = makeStream();
    let fetches = 0;
    const ctrl = makeController(stream, async () => {
      fetches += 1;
      return okResponse();
    });

    ctrl.start();
    await settle();
    assert.equal(fetches, 1);

    stream.emit('leads_changed');
    await settle();
    assert.equal(fetches, 2);

    ctrl.stop();
  });

  it('polls once more after an in-flight poll when leads_changed arrives during it', async () => {
    const stream = makeStream();
    let fetches = 0;
    let release = null;
    const ctrl = makeController(stream, () => {
      fetches += 1;
      if (fetches === 1) {
        return new Promise((resolve) => { release = resolve; });
      }
      return Promise.resolve(okResponse());
    });

    ctrl.start();
    stream.emit('leads_changed');
    stream.emit('leads_changed');
    await settle();
    assert.equal(fetches, 1);

    release(okResponse());
    await settle();
    assert.equal(fetches, 2);

    ctrl.stop();
  });

  it('polls on stream open so a reconnect catches up', async () => {
    const stream = makeStream();
    let fetches = 0;
    const ctrl = makeController(stream, async () => {
      fetches += 1;
      return okResponse();
    });

    ctrl.start();
    await settle();
    assert.equal(fetches, 1);

    stream.emit('open');
    await settle();
    assert.equal(fetches, 2);

    ctrl.stop();
  });
});

describe('budget notes', () => {
  function setup({ notes, permission = 'granted', stored = '1', fail = false, clock = { now: 1_000_000 } } = {}) {
    const storage = makeStorage();
    storage.setItem('qw_alerts_enabled', stored);
    const shown = [];
    const asked = [];
    function Note(title, opts) { shown.push({ title, ...opts }); }
    Note.permission = permission;
    const env = {
      win: { setInterval: () => 1, clearInterval() {}, addEventListener() {}, location: { href: '' }, focus() {} },
      doc: {
        title: 'qw', hidden: false, addEventListener() {},
        getElementById: (id) => (id === 'qw-alerts-btn' ? { dataset: {}, addEventListener() {}, setAttribute() {} } : null),
      },
      fetchFn: async (url, init) => {
        asked.push({ url, init });
        if (url !== '/api/budget') return { ok: true, json: async () => ({ leads: [] }) };
        if (fail) throw new Error('offline');
        return { ok: true, json: async () => ({ notes: notes.current }) };
      },
      storage,
      NotificationCtor: Note,
      nowFn: () => clock.now,
    };
    return { controller: createController(env), shown, asked, clock };
  }

  const note = (day, level) => ({ key: `${day}:${level}`, title: `t${level}`, body: 'b' });
  const later = async (ctx) => { ctx.clock.now += POLL_MS; await ctx.controller.poll(); };

  it('shows each threshold once a day', async () => {
    const notes = { current: [note('d1', 80)] };
    const ctx = setup({ notes });
    await ctx.controller.poll();
    ctx.clock.now += 11 * 60 * 1000;
    await ctx.controller.poll();
    notes.current = [note('d1', 80), note('d1', 100)];
    await later(ctx);
    notes.current = [note('d2', 80)];
    await later(ctx);

    assert.deepEqual(ctx.shown.map((item) => item.title), ['t80', 't100', 't80']);
    assert.equal(ctx.shown[0].body, 'b');
  });

  it('asks at most once per interval and with a time limit', async () => {
    const ctx = setup({ notes: { current: [] } });
    await ctx.controller.poll();
    await ctx.controller.poll();

    const budget = ctx.asked.filter((call) => call.url === '/api/budget');
    assert.equal(budget.length, 1);
    assert.ok(budget[0].init.signal);
  });

  it('asks nothing while alerts are off', async () => {
    const ctx = setup({ notes: { current: [note('d1', 80)] }, stored: '0' });
    await ctx.controller.poll();

    assert.equal(ctx.asked.filter((call) => call.url === '/api/budget').length, 0);
    assert.equal(ctx.shown.length, 0);
  });

  it('stays quiet when the budget cannot be read', async () => {
    const ctx = setup({ notes: { current: [] }, fail: true });
    await ctx.controller.poll();

    assert.equal(ctx.shown.length, 0);
  });
});
