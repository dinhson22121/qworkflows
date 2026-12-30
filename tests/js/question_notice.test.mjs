import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');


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

function createDoc() {
  const doc = { createElement: (tag) => new Node(doc, tag) };
  doc.body = new Node(doc, 'body');
  doc.activeElement = doc.body;
  return doc;
}

const PERM_HINT = 'Check this before you allow it. qworkflows cannot undo it.';
const QUESTION_NOTICE = 'The lead is waiting for your answer.';
const labels = { 'chat.perm.notice': PERM_HINT, 'chat.question.notice': QUESTION_NOTICE };

const questionRow = (decision) => ({
  key: 'q-1',
  kind: 'permission',
  requestId: 'q-1',
  toolName: 'AskUserQuestion',
  summary: '',
  detail: '',
  detailTruncated: false,
  decision,
  questions: [{ question: 'Which?', options: [{ label: 'A' }, { label: 'B' }], multiSelect: false }],
});

const toolRow = (decision) => ({
  key: 'p-1',
  kind: 'permission',
  requestId: 'p-1',
  toolName: 'Write',
  summary: 'main.go',
  detail: '',
  detailTruncated: false,
  decision,
  questions: [],
});

function renderRows(t, rows) {
  const doc = createDoc();
  const previous = globalThis.document;
  globalThis.document = doc;
  t.after(() => { globalThis.document = previous; });
  const log = doc.createElement('div');
  doc.body.appendChild(log);
  chat.createLogRenderer(log, { doc, labels, answer() {}, decide() {} })(rows);
  return log;
}

function noticeTexts(log) {
  return log.querySelectorAll('.chat-perm-notice').map((node) => node.textContent);
}

describe('the hint under a permission card', () => {
  test('is not shown on an answered question', (t) => {
    const log = renderRows(t, [questionRow('allow')]);
    assert.deepEqual(noticeTexts(log), []);
  });

  test('stays on a settled tool approval', (t) => {
    const log = renderRows(t, [toolRow('allow')]);
    assert.deepEqual(noticeTexts(log), [PERM_HINT]);
  });

  test('stays on a pending tool approval', (t) => {
    const log = renderRows(t, [toolRow(null)]);
    assert.deepEqual(noticeTexts(log), [PERM_HINT]);
  });

  test('a pending question shows only the waiting notice', (t) => {
    const log = renderRows(t, [questionRow(null)]);
    assert.deepEqual(noticeTexts(log), [QUESTION_NOTICE]);
  });
});
