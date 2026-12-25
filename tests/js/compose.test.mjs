import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');
const history = require('../../internal/platform/web/assets/static/history.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));

function compose(t, { fromBottom = 0, contentHeight = 22 } = {}) {
  const previous = { fetch: globalThis.fetch };
  t.after(() => Object.assign(globalThis, previous));
  const sent = [];
  globalThis.fetch = async (url, init) => {
    sent.push(init.body);
    return { ok: true, status: 200, text: async () => '', headers: { get: () => '' } };
  };
  const listeners = {};
  const input = {
    value: '',
    content: contentHeight,
    style: { height: '' },
    get scrollHeight() { return this.content; },
    addEventListener: (type, fn) => { listeners[type] = fn; },
  };
  const log = { scrollHeight: 1000, clientHeight: 400, scrollTop: 600 - fromBottom };
  const send = { disabled: false, addEventListener() {} };
  const nodes = { 'chat-input': input, 'chat-send': send, 'chat-log': log };
  const ctx = { doc: { getElementById: (id) => nodes[id] ?? null }, banner: { textContent: '', hidden: true }, setSending() {} };
  chat.bindCompose({ labels: {}, messagesUrl: '/m' }, ctx);
  const press = (init) => {
    let prevented = false;
    listeners.keydown({ key: 'Enter', shiftKey: false, isComposing: false, keyCode: 13, preventDefault: () => { prevented = true; }, ...init });
    return prevented;
  };
  return { input, log, listeners, sent, press };
}

for (const [name, init] of [['while composing', { isComposing: true }], ['that Safari reports after composing', { keyCode: 229 }]]) {
  test(`Enter ${name} sends nothing`, (t) => {
    const h = compose(t);
    h.input.value = 'tiếng việt';
    assert.equal(h.press(init), false);
    assert.equal(h.sent.length, 0);
  });
}

test('the message box grows with its text up to its maximum', (t) => {
  const h = compose(t);
  h.input.content = 90;
  h.listeners.input();
  assert.equal(h.input.style.height, '90px');
  h.input.content = 600;
  h.listeners.input();
  assert.equal(h.input.style.height, '140px');
});

test('the message box shrinks again after sending', async (t) => {
  const h = compose(t);
  h.input.value = 'a\nb\nc';
  h.input.content = 70;
  h.listeners.input();
  h.input.content = 22;
  h.press({});
  await flush();
  assert.equal(h.input.style.height, '22px');
});

test('a reader at the bottom stays there while the box grows', (t) => {
  const h = compose(t);
  h.input.content = 90;
  h.listeners.input();
  assert.equal(h.log.scrollTop, 1000);
});

test('a reader higher up is not moved', (t) => {
  const h = compose(t, { fromBottom: 300 });
  h.input.content = 90;
  h.listeners.input();
  assert.equal(h.log.scrollTop, 300);
});

test('Enter that only confirms an input method does not submit the history search', () => {
  const listeners = {};
  history.createHistoryController({ document: { addEventListener: (type, fn) => { listeners[type] = fn; }, getElementById: () => null } }).start();
  const press = (init) => {
    let prevented = false;
    listeners.keydown({ key: 'Enter', target: { tagName: 'INPUT' }, preventDefault: () => { prevented = true; }, ...init });
    return prevented;
  };
  assert.equal(press({ keyCode: 229 }), true);
  assert.equal(press({ isComposing: true }), true);
  assert.equal(press({ keyCode: 13 }), false);
});
