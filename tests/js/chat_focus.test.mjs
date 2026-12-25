import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');

const flush = () => new Promise((resolve) => setImmediate(resolve));

class Node {
  constructor(doc, tagName) {
    Object.assign(this, { doc, tagName: tagName.toUpperCase(), childNodes: [], parentNode: null, className: '', textContent: '', listeners: {}, off: false });
  }

  get disabled() {
    return this.off;
  }

  set disabled(value) {
    this.off = value;
    if (value && this.doc.activeElement === this) this.doc.activeElement = this.doc.body;
  }

  appendChild(node) {
    node.parentNode = this;
    this.childNodes.push(node);
    return node;
  }

  append(...nodes) {
    nodes.forEach((node) => this.appendChild(node));
  }

  replaceWith(node) {
    const siblings = this.parentNode.childNodes;
    siblings[siblings.indexOf(this)] = node;
    node.parentNode = this.parentNode;
    if (this.contains(this.doc.activeElement)) this.doc.activeElement = this.doc.body;
    this.parentNode = null;
  }

  contains(node) {
    for (let current = node; current; current = current.parentNode) {
      if (current === this) return true;
    }
    return false;
  }

  matches(selector) {
    return selector.split(',').some((part) => this.className.split(' ').includes(part.trim().slice(1)));
  }

  closest(selector) {
    for (let current = this; current; current = current.parentNode) {
      if (current.matches(selector)) return current;
    }
    return null;
  }

  querySelectorAll(selector) {
    return this.childNodes.flatMap((child) => [...(child.matches(selector) ? [child] : []), ...child.querySelectorAll(selector)]);
  }

  addEventListener(type, fn) {
    this.listeners[type] = fn;
  }

  setAttribute(name, value) {
    this[name] = value;
  }

  focus() {
    if (!this.off) this.doc.activeElement = this;
  }
}

function fixture(t, respond) {
  const doc = { createElement: (tag) => new Node(doc, tag), getElementById: (id) => (id === 'chat-input' ? doc.input : null) };
  doc.body = new Node(doc, 'body');
  doc.activeElement = doc.body;
  const previous = { document: globalThis.document, fetch: globalThis.fetch };
  globalThis.document = doc;
  globalThis.fetch = async () => respond();
  t.after(() => Object.assign(globalThis, previous));
  const log = doc.createElement('div');
  doc.input = doc.createElement('textarea');
  doc.input.disabled = true;
  doc.body.append(log, doc.input);
  const ctx = { doc, labels: {}, banner: { textContent: '', hidden: true }, answer() {} };
  ctx.decide = (requestId, decision, buttons) => chat.submitDecision({ labels: {}, decisionBase: '/api/leads/l' }, ctx, requestId, { decision }, buttons);
  ctx.labels['chat.state.stopped'] = 'Stopped';
  return { doc, log, ctx, render: chat.createLogRenderer(log, ctx) };
}

const pending = (id) => ({ key: id, kind: 'permission', requestId: id, toolName: 'Write', summary: 's', detail: '', detailTruncated: false, decision: null, questions: [] });
const accepted = () => ({ ok: true, status: 200, text: async () => '', headers: { get: () => '' } });
const refused = () => ({ ok: false, status: 500, json: async () => ({}), headers: { get: () => '' } });
const decidedElsewhere = () => ({ ok: false, status: 409, json: async () => ({ error: 'unknown_request' }), headers: { get: () => '' } });

function press(doc, log, selector) {
  const button = log.querySelectorAll(selector)[0];
  button.focus();
  button.listeners.click();
  return button;
}

describe('open cards of a lead that is gone', () => {
  const question = { ...pending('q'), questions: [{ question: 'Which?', options: [{ label: 'A' }, { label: 'B' }] }] };

  test('lose their buttons, say stopped and leave focus on the log', (t) => {
    const { doc, log, render } = fixture(t, accepted);
    const state = { lastSeq: 2, rows: [pending('a'), question] };
    render(state.rows);
    log.querySelectorAll('.chat-perm-deny')[0].focus();
    render(chat.settlePending(state).rows);
    assert.equal(log.querySelectorAll('.chat-perm-allow, .chat-perm-deny, .chat-question-answer, .chat-question-skip, .chat-question-option').length, 0);
    assert.deepEqual(log.querySelectorAll('.chat-perm-result').map((node) => node.textContent), ['⎿ Stopped', '⎿ Stopped']);
    assert.equal(doc.activeElement, log);
  });

  test('leaves decided rows as they are', () => {
    const state = { lastSeq: 1, rows: [{ ...pending('a'), decision: 'allow' }] };
    assert.equal(chat.settlePending(state).rows[0], state.rows[0]);
  });
});

describe('keyboard focus while a decision is submitted', () => {
  test('stays on the card while the buttons are disabled, then leaves it for the log', (t) => {
    const { doc, log, render } = fixture(t, accepted);
    const row = pending('a');
    render([row]);
    press(doc, log, '.chat-perm-allow');
    assert.equal(doc.activeElement.tagName, 'DIV');
    render([{ ...row, decision: 'allow' }]);
    assert.equal(doc.activeElement, log);
  });

  test('moves to the next pending card', (t) => {
    const { doc, log, render } = fixture(t, accepted);
    const [first, second] = [pending('a'), pending('b')];
    render([first, second]);
    press(doc, log, '.chat-perm-allow');
    render([{ ...first, decision: 'allow' }, second]);
    assert.equal(doc.activeElement, log.childNodes[1]);
  });

  test('returns to the pressed button when the server refuses', async (t) => {
    const { doc, log, render } = fixture(t, refused);
    render([pending('a')]);
    const deny = press(doc, log, '.chat-perm-deny');
    await flush();
    assert.equal(doc.activeElement, deny);
  });
});

describe('a decision another tab made first', () => {
  for (const selector of ['.chat-perm-allow', '.chat-question-skip']) {
    test(`shows no error and keeps ${selector} waiting for the outcome`, async (t) => {
      const { doc, log, ctx, render } = fixture(t, decidedElsewhere);
      const row = pending('a');
      render([selector === '.chat-perm-allow' ? row : { ...row, questions: [{ question: 'Which?', options: [{ label: 'A' }, { label: 'B' }] }] }]);

      const button = press(doc, log, selector);
      await flush();

      assert.equal(ctx.banner.hidden, true);
      assert.equal(button.disabled, true);
    });
  }
});
