import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const pane = require('../../internal/platform/web/assets/static/pane.js');

function makeClassList(initial = []) {
  const set = new Set(initial);
  return {
    add: (...c) => c.forEach((x) => set.add(x)),
    remove: (...c) => c.forEach((x) => set.delete(x)),
    toggle: (c, force) => (force === undefined ? (set.has(c) ? (set.delete(c), false) : (set.add(c), true)) : (force ? set.add(c) : set.delete(c), Boolean(force))),
    contains: (c) => set.has(c),
  };
}

function makeEl(tag, id = '') {
  const listeners = new Map();
  const attrs = new Map();
  const children = [];
  let textVal = '';
  let textWrites = 0;
  const el = {
    tagName: tag.toUpperCase(),
    id,
    hidden: false,
    disabled: false,
    value: '',
    scrollTop: 0,
    scrollHeight: 200,
    clientHeight: 200,
    dataset: {},
    classList: makeClassList(),
    children,
    parentNode: null,
    get textContent() {
      return textVal;
    },
    set textContent(v) {
      textWrites += 1;
      textVal = String(v ?? '');
    },
    get _textWrites() {
      return textWrites;
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
      if (k.startsWith('data-')) {
        const prop = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        el.dataset[prop] = String(v);
      }
    },
    getAttribute(k) {
      return attrs.has(k) ? attrs.get(k) : null;
    },
    removeAttribute(k) {
      attrs.delete(k);
    },
    hasAttribute(k) {
      return attrs.has(k);
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = listeners.get(type);
      if (!list) return;
      const idx = list.indexOf(fn);
      if (idx >= 0) list.splice(idx, 1);
    },
    dispatchEvent(event) {
      event.target = event.target || el;
      for (const fn of [...(listeners.get(event.type) || [])]) fn(event);
      return true;
    },
    appendChild(child) {
      child.parentNode = el;
      children.push(child);
      return child;
    },
    replaceChildren(...nodes) {
      children.length = 0;
      for (const n of nodes) el.appendChild(n);
    },
    querySelector(sel) {
      if (sel === '.pane-open-btn') return children.find((c) => c.classList.contains('pane-open-btn')) || null;
      return null;
    },
    querySelectorAll(sel) {
      if (sel === 'button') return children.filter((c) => c.tagName === 'BUTTON');
      return [];
    },
    click() {
      el.dispatchEvent({ type: 'click', target: el, preventDefault() {} });
    },
    focus() {},
  };
  return el;
}

function makeFakeTimers() {
  let now = 0;
  let nextId = 1;
  const tasks = new Map();
  return {
    setTimeout(fn, ms) {
      const id = nextId++;
      tasks.set(id, { fn, at: now + ms });
      return id;
    },
    clearTimeout(id) {
      tasks.delete(id);
    },
    async advance(ms) {
      now += ms;
      for (const [id, t] of [...tasks.entries()]) {
        if (t.at <= now) {
          tasks.delete(id);
          t.fn();
          await Promise.resolve();
        }
      }
      await new Promise((r) => setImmediate(r));
    },
    pendingCount() {
      return tasks.size;
    },
  };
}

function makeFixture(agentId = 'lead-1') {
  const panel = makeEl('section', 'ws-panel');
  panel.setAttribute('data-agent-id', agentId);
  panel.setAttribute('data-tab', 'chat');
  const tab = makeEl('button', 'ws-tab-pane');
  tab.hidden = true;
  const paneRoot = makeEl('div', 'ws-pane-pane');
  paneRoot.dataset = {
    labelOpen: 'Open terminal',
    labelSent: 'Sent.',
    labelEnded: 'The session has ended.',
    labelStale: 'Showing previous screen.',
    labelQuestionChanged: 'The question changed.',
    labelKeyUp: 'Up',
    labelKeyDown: 'Down',
    labelKeyEnter: 'Enter',
    labelErrNetwork: 'Network error.',
    labelErrUnavailable: 'Unavailable.',
    labelErrBusy: 'Busy.',
    labelErrWritingOff: 'Writing off.',
    labelErrQuestionOpen: 'Question open.',
    labelErrTextTooLong: 'Too long.',
    labelErrGeneric: 'Generic error.',
  };
  const nameEl = makeEl('span', 'ws-pane-name');
  const statusEl = makeEl('p', 'ws-pane-status');
  statusEl.hidden = true;
  const screenWrap = makeEl('div', 'ws-pane-screen-wrap');
  const screenEl = makeEl('pre', 'ws-pane-screen');
  const controlsEl = makeEl('div', 'ws-pane-controls');
  controlsEl.hidden = true;
  const readonlyEl = makeEl('p', 'ws-pane-readonly');
  readonlyEl.hidden = true;
  const questionHintEl = makeEl('p', 'ws-pane-question-hint');
  questionHintEl.hidden = true;
  const questionChatEl = makeEl('p', 'ws-pane-question-chat');
  const keysEl = makeEl('div', 'ws-pane-keys');
  keysEl.hidden = true;
  const composeEl = makeEl('div', 'ws-pane-compose');
  composeEl.hidden = true;
  const inputEl = makeEl('textarea', 'ws-pane-input');
  const escBtn = makeEl('button', 'ws-pane-esc');
  const sendBtn = makeEl('button', 'ws-pane-send');
  const chatReadonly = makeEl('footer', '');
  chatReadonly.classList.add('chat-readonly');

  const byId = new Map([
    ['ws-panel', panel],
    ['ws-tab-pane', tab],
    ['ws-pane-pane', paneRoot],
    ['ws-pane-name', nameEl],
    ['ws-pane-status', statusEl],
    ['ws-pane-screen-wrap', screenWrap],
    ['ws-pane-screen', screenEl],
    ['ws-pane-controls', controlsEl],
    ['ws-pane-readonly', readonlyEl],
    ['ws-pane-question-hint', questionHintEl],
    ['ws-pane-question-chat', questionChatEl],
    ['ws-pane-keys', keysEl],
    ['ws-pane-compose', composeEl],
    ['ws-pane-input', inputEl],
    ['ws-pane-esc', escBtn],
    ['ws-pane-send', sendBtn],
  ]);

  const docListeners = new Map();
  const doc = {
    hidden: false,
    getElementById: (id) => byId.get(id) || null,
    querySelector: (sel) => (sel === '.ws-pane .chat-readonly' ? chatReadonly : null),
    createElement: (tag) => makeEl(tag),
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const list = docListeners.get(type);
      if (!list) return;
      const idx = list.indexOf(fn);
      if (idx >= 0) list.splice(idx, 1);
    },
    dispatchEvent(event) {
      for (const fn of [...(docListeners.get(event.type) || [])]) fn(event);
      return true;
    },
  };

  let assignedUrl = null;
  const stored = new Map();
  const sessionStorage = {
    getItem: (key) => stored.get(key) ?? null,
    setItem: (key, value) => stored.set(key, value),
    removeItem: (key) => stored.delete(key),
  };
  const win = {
    sessionStorage,
    location: { assign: (u) => { assignedUrl = u; } },
    get assignedUrl() { return assignedUrl; },
  };
  return {
    doc,
    win,
    panel,
    tab,
    paneRoot,
    nameEl,
    statusEl,
    screenWrap,
    screenEl,
    controlsEl,
    readonlyEl,
    questionHintEl,
    questionChatEl,
    keysEl,
    composeEl,
    inputEl,
    escBtn,
    sendBtn,
    chatReadonly,
  };
}

function jsonResp(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    redirected: false,
    url: 'http://localhost/api/panes/lead-1',
    async json() { return body; },
  };
}

describe('pane pure helpers', () => {
  test('nextDelay returns 1s active, backs off up to 10s on errors, 10s inactive', () => {
    assert.equal(pane.nextDelay(0, true), 1000);
    assert.equal(pane.nextDelay(1, true), 2000);
    assert.equal(pane.nextDelay(2, true), 4000);
    assert.equal(pane.nextDelay(5, true), 10000);
    assert.equal(pane.nextDelay(0, false), 10000);
  });

  test('shouldSendOnKeydown sends on plain Enter only (not Shift+Enter or IME)', () => {
    assert.equal(pane.shouldSendOnKeydown({ key: 'Enter', shiftKey: false, isComposing: false, keyCode: 13 }), true);
    assert.equal(pane.shouldSendOnKeydown({ key: 'Enter', shiftKey: true, isComposing: false, keyCode: 13 }), false);
    assert.equal(pane.shouldSendOnKeydown({ key: 'Enter', shiftKey: false, isComposing: true, keyCode: 13 }), false);
    assert.equal(pane.shouldSendOnKeydown({ key: 'Enter', shiftKey: false, isComposing: false, keyCode: 229 }), false);
    assert.equal(pane.shouldSendOnKeydown({ key: 'a', shiftKey: false, isComposing: false, keyCode: 65 }), false);
  });

  test('isNearBottom detects reader at bottom vs scrolled up', () => {
    assert.equal(pane.isNearBottom({ scrollTop: 180, clientHeight: 200, scrollHeight: 400 }), true);
    assert.equal(pane.isNearBottom({ scrollTop: 100, clientHeight: 200, scrollHeight: 400 }), false);
  });
});

describe('pane bind lifecycle', () => {
  test('does nothing for empty agent id', async () => {
    const fx = makeFixture('');
    const timers = makeFakeTimers();
    let calls = 0;
    pane.bind({ doc: fx.doc, win: fx.win, fetchFn: async () => { calls++; return jsonResp(200, {}); }, timers });
    await timers.advance(15000);
    assert.equal(calls, 0);
    assert.equal(fx.tab.hidden, true);
  });

  test('initial 404 keeps tab hidden and probes every 10s while visible', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    let calls = 0;
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async () => {
        calls++;
        if (calls === 1) return jsonResp(404, { error: 'pane_not_found' });
        return jsonResp(200, { name: 'claude-pro', screen: 'hello', columns: 80, writable: false, question: '' });
      },
      timers,
    });
    await timers.advance(0);
    assert.equal(calls, 1);
    assert.equal(fx.tab.hidden, true);
    await timers.advance(9000);
    assert.equal(calls, 1);
    await timers.advance(1000);
    assert.equal(calls, 2);
    assert.equal(fx.tab.hidden, false);
    assert.equal(fx.readonlyEl.hidden, false);
    assert.equal(fx.composeEl.hidden, true);
    assert.ok(fx.chatReadonly.querySelector('.pane-open-btn'));
  });

  test('polls every 1s when open, stops when hidden or switched away, preserves unchanged screen', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    let calls = 0;
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async () => {
        calls++;
        return jsonResp(200, { name: 'p1', screen: 'same screen', columns: 80, writable: true, question: '' });
      },
      timers,
    });
    await timers.advance(0);
    assert.equal(fx.screenEl._textWrites, 1);

    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange', detail: { tab: 'pane' } });
    await timers.advance(0);
    const writesAfterSecond = fx.screenEl._textWrites;
    assert.equal(writesAfterSecond, 1);

    await timers.advance(1000);
    assert.equal(calls, 3);
    assert.equal(fx.screenEl._textWrites, 1);

    fx.doc.hidden = true;
    fx.doc.dispatchEvent({ type: 'visibilitychange' });
    await timers.advance(5000);
    assert.equal(calls, 3);
  });

  test('drops stale responses from older requests or another agent', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    const resolvers = [];
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: () => new Promise((res) => resolvers.push(res)),
      timers,
    });
    await timers.advance(0);
    assert.equal(resolvers.length, 1);

    fx.panel.setAttribute('data-agent-id', 'lead-2');
    fx.doc.dispatchEvent({ type: 'qw:refreshed' });
    await timers.advance(0);
    assert.equal(resolvers.length, 2);

    resolvers[1](jsonResp(200, { name: 'p2', screen: 'lead 2 screen', columns: 80, writable: false, question: '' }));
    await timers.advance(0);
    assert.equal(fx.screenEl.textContent, 'lead 2 screen');

    resolvers[0](jsonResp(200, { name: 'p1', screen: 'stale lead 1', columns: 80, writable: false, question: '' }));
    await timers.advance(0);
    assert.equal(fx.screenEl.textContent, 'lead 2 screen');
  });

  test('404 after being available shows session ended and disables input', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    let step = 0;
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async () => {
        step++;
        if (step === 1) return jsonResp(200, { name: 'p1', screen: 'alive', columns: 80, writable: true, question: '' });
        return jsonResp(404, { error: 'pane_not_found' });
      },
      timers,
    });
    await timers.advance(0);
    assert.equal(fx.tab.hidden, false);
    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange', detail: { tab: 'pane' } });
    await timers.advance(0);
    assert.equal(fx.screenEl.textContent, 'The session has ended.');
    assert.equal(fx.inputEl.disabled, true);
    assert.equal(fx.sendBtn.disabled, true);
  });

  test('error keeps old screen, marks stale, and backs off polling', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    let calls = 0;
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async () => {
        calls++;
        if (calls === 1) return jsonResp(200, { name: 'p1', screen: 'good screen', columns: 80, writable: true, question: '' });
        return jsonResp(503, { error: 'pane_unavailable' });
      },
      timers,
    });
    await timers.advance(0);
    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange', detail: { tab: 'pane' } });
    await timers.advance(0);
    assert.equal(fx.screenEl.textContent, 'good screen');
    assert.equal(fx.screenWrap.classList.contains('is-stale'), true);
    assert.equal(fx.statusEl.hidden, false);
    await timers.advance(1000);
    assert.equal(calls, 2);
    await timers.advance(1000);
    assert.equal(calls, 3);
  });

  test('writable send, failed message stays in textarea, question keys, question_changed, and Esc interrupt', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    const sent = [];
    let mode = 'normal';
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async (url, init) => {
        sent.push({ url, method: init?.method || 'GET', body: init?.body ? JSON.parse(init.body) : null });
        if ((init?.method || 'GET') === 'GET') {
          if (mode === 'question') {
            return jsonResp(200, { name: 'p1', screen: 'Pick:\n1. Allow\n2. Deny', columns: 80, writable: true, question: 'q-42', keys: ['up', 'down', 'enter', '1', '2'] });
          }
          return jsonResp(200, { name: 'p1', screen: 'ready', columns: 80, writable: true, question: '' });
        }
        if (url.endsWith('/messages')) {
          if (mode === 'fail-msg') return jsonResp(503, { error: 'pane_unavailable' });
          return jsonResp(200, { name: 'p1', screen: 'after msg', columns: 80, writable: true, question: '' });
        }
        if (url.endsWith('/keys')) {
          if (mode === 'q-changed') return jsonResp(409, { error: 'question_changed', screen: 'new prompt\n1. Yes', question: 'q-99', writable: true });
          return jsonResp(200, { name: 'p1', screen: 'after key', columns: 80, writable: true, question: '' });
        }
        return jsonResp(404, {});
      },
      timers,
    });
    await timers.advance(0);

    mode = 'fail-msg';
    fx.inputEl.value = 'keep me';
    fx.sendBtn.click();
    await timers.advance(0);
    assert.equal(fx.inputEl.value, 'keep me');
    assert.equal(fx.statusEl.hidden, false);

    mode = 'normal';
    fx.sendBtn.click();
    await timers.advance(0);
    assert.equal(fx.inputEl.value, '');
    assert.equal(fx.screenEl.textContent, 'after msg');

    fx.escBtn.click();
    await timers.advance(0);
    assert.deepEqual(sent.at(-1).body, { key: 'escape', question: '' });

    mode = 'question';
    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange', detail: { tab: 'pane' } });
    await timers.advance(0);
    assert.equal(fx.inputEl.disabled, true);
    assert.equal(fx.keysEl.hidden, false);
    const keyBtns = fx.keysEl.querySelectorAll('button');
    assert.deepEqual(keyBtns.map((b) => b.dataset.paneKey), ['up', 'down', 'enter', '1', '2']);

    mode = 'q-changed';
    keyBtns[3].click();
    await timers.advance(0);
    assert.deepEqual(sent.at(-1).body, { key: '1', question: 'q-42' });
    assert.equal(fx.statusEl.textContent, 'The question changed.');
  });

  test('redirects to /login on 401', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async () => jsonResp(401, { error: 'unauthorized' }),
      timers,
    });
    await timers.advance(0);
    assert.equal(fx.win.assignedUrl, '/login');
  });

  test('keeps scroll position when scrolled up and follows bottom when at bottom', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    let n = 0;
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: async () => {
        n++;
        return jsonResp(200, { name: 'p1', screen: 'line ' + n, columns: 80, writable: false, question: '' });
      },
      timers,
    });
    await timers.advance(0);
    fx.screenWrap.scrollHeight = 600;
    fx.screenWrap.clientHeight = 200;
    fx.screenWrap.scrollTop = 100;
    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange', detail: { tab: 'pane' } });
    await timers.advance(0);
    assert.equal(fx.screenWrap.scrollTop, 100);

    fx.screenWrap.scrollTop = 400;
    await timers.advance(1000);
    assert.equal(fx.screenWrap.scrollTop, 600);
  });

  test('never runs two GETs in flight at the same time and disables buttons while sending', async () => {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    let getCount = 0;
    let resolvePost;
    pane.bind({
      doc: fx.doc,
      win: fx.win,
      fetchFn: (url, init) => {
        if ((init?.method || 'GET') === 'POST') {
          return new Promise((res) => { resolvePost = res; });
        }
        getCount++;
        if (getCount === 1) return Promise.resolve(jsonResp(200, { name: 'p1', screen: 'hi', columns: 80, writable: true, question: '' }));
        return new Promise(() => {});
      },
      timers,
    });
    await timers.advance(0);
    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange', detail: { tab: 'pane' } });
    await timers.advance(5000);
    assert.equal(getCount, 2);

    fx.inputEl.value = 'ls';
    fx.sendBtn.click();
    assert.equal(fx.sendBtn.disabled, true);
    assert.equal(fx.escBtn.disabled, true);
    resolvePost(jsonResp(200, { name: 'p1', screen: 'after ls', columns: 80, writable: true, question: '' }));
    await timers.advance(0);
    assert.equal(fx.sendBtn.disabled, false);
    assert.equal(fx.escBtn.disabled, false);
  });

  async function opened(answers) {
    const fx = makeFixture('lead-1');
    const timers = makeFakeTimers();
    const events = [];
    fx.win.CustomEvent = class { constructor(type) { this.type = type; } };
    fx.doc.addEventListener('qw:tabsavailable', () => events.push(fx.tab.hidden));
    let call = 0;
    pane.bind({ doc: fx.doc, win: fx.win, timers, fetchFn: async () => answers[Math.min(call++, answers.length - 1)] });
    await timers.advance(0);
    fx.panel.setAttribute('data-tab', 'pane');
    fx.doc.dispatchEvent({ type: 'qw:tabchange' });
    await timers.advance(0);
    return { fx, timers, events };
  }

  const view = (over) => jsonResp(200, { name: 'p1', screen: '❯ 1. Yes\n  2. No', columns: 80, writable: true, question: 'q', keys: ['up', 'down', 'enter', '1', '2'], ...over });

  test('the answer buttons stay the same elements while the question stays', async () => {
    const { fx, timers } = await opened([view()]);
    const before = [...fx.keysEl.children];
    await timers.advance(1000);
    assert.equal(before.length, 5);
    assert.ok(before.every((btn, index) => btn === fx.keysEl.children[index]));
  });

  test('a session that comes back after a 404 is shown again', async () => {
    const { fx, timers } = await opened([view(), jsonResp(404, {}), view({ screen: 'back', question: '' })]);
    assert.equal(fx.screenEl.textContent, 'The session has ended.');
    await timers.advance(10000);
    assert.equal(fx.screenEl.textContent, 'back');
    assert.equal(fx.inputEl.disabled, false);
  });

  test('tells the tabs once that the terminal is available', async () => {
    const { events, timers } = await opened([view()]);
    await timers.advance(1000);
    assert.deepEqual(events, [false]);
  });

  test('the chat tab keeps the question state fresh while writing is on', async () => {
    const { fx, timers } = await opened([view({ question: '' }), view({ question: '' }), view()]);
    fx.panel.setAttribute('data-tab', 'chat');
    fx.doc.dispatchEvent({ type: 'qw:tabchange' });
    await timers.advance(2000);
    assert.equal(fx.controlsEl.dataset.writable, 'true');
    assert.equal(fx.questionChatEl.hidden, false);
    assert.equal(fx.inputEl.disabled, true);
  });

  test('a sent note stays for some refreshes and then goes', async () => {
    const { fx, timers } = await opened([view({ question: '' })]);
    fx.inputEl.value = 'hi';
    fx.sendBtn.click();
    await timers.advance(0);
    assert.equal(fx.statusEl.textContent, 'Sent.');
    await timers.advance(1000);
    assert.equal(fx.statusEl.textContent, 'Sent.');
    for (let round = 0; round < 4; round++) await timers.advance(1000);
    assert.equal(fx.statusEl.hidden, true);
  });

  test('a draft stays with its own lead', async () => {
    const { fx, timers } = await opened([view({ question: '' })]);
    const go = async (id) => {
      fx.panel.setAttribute('data-agent-id', id);
      fx.doc.dispatchEvent({ type: 'qw:refreshed' });
      await timers.advance(0);
    };
    fx.inputEl.value = 'for lead one';
    await go('lead-2');
    assert.equal(fx.inputEl.value, '');
    await go('lead-1');
    assert.equal(fx.inputEl.value, 'for lead one');
  });

  test('answer buttons are never disabled, so the keyboard focus stays', async () => {
    const { fx, timers } = await opened([view(), view(), view({ question: 'q2' })]);
    fx.keysEl.children[1].click();
    assert.equal(fx.keysEl.children[1].disabled, false);
    assert.equal(fx.keysEl.children[1].getAttribute('aria-disabled'), 'true');
    await timers.advance(0);
    assert.equal(fx.keysEl.children[1].getAttribute('aria-disabled'), 'false');
  });

  test('a yes or no question offers y and n', async () => {
    const { fx } = await opened([view({ keys: ['y', 'n', 'enter'] })]);
    assert.deepEqual(fx.keysEl.children.map((btn) => btn.dataset.paneKey), ['y', 'n', 'enter']);
  });

  test('a draft survives a page load and goes once it is sent', async () => {
    const { fx, timers } = await opened([view({ question: '' })]);
    fx.inputEl.value = 'half written';
    fx.inputEl.dispatchEvent({ type: 'input' });
    fx.inputEl.value = '';
    const again = pane.bind({ doc: fx.doc, win: fx.win, timers, fetchFn: async () => view({ question: '' }) });
    assert.equal(fx.inputEl.value, 'half written');
    again.stop();
    fx.sendBtn.click();
    await timers.advance(0);
    assert.equal(fx.win.sessionStorage.getItem('qw_pane_draft:lead-1'), null);
  });
});
