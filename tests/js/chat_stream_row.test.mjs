import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const chat = require('../../internal/platform/web/assets/static/chat.js');

function fakeDocument() {
  const make = (tag) => ({
    tagName: tag,
    className: '',
    childNodes: [],
    parentNode: null,
    set textContent(value) { this.childNodes = value === '' ? [] : [text(String(value))]; },
    get textContent() { return this.childNodes.map((node) => node.textContent).join(''); },
    get firstChild() { return this.childNodes[0] ?? null; },
    appendChild(node) { node.parentNode = this; this.childNodes.push(node); return node; },
    append(...nodes) { nodes.forEach((node) => this.appendChild(node)); },
    remove() { this.parentNode.childNodes = this.parentNode.childNodes.filter((node) => node !== this); },
    replaceWith(node) { const list = this.parentNode.childNodes; list[list.indexOf(this)] = node; node.parentNode = this.parentNode; },
    contains: () => false,
    querySelector(selector) {
      const wanted = selector.slice(1);
      for (const node of this.childNodes) {
        if (node.className === wanted) return node;
        const found = node.querySelector?.(selector);
        if (found) return found;
      }
      return null;
    },
  });
  const text = (data) => ({
    data,
    calls: [],
    get textContent() { return this.data; },
    appendData(more) { this.calls.push('append'); this.data += more; },
  });
  return { createElement: make, createTextNode: text, activeElement: null };
}

function stream(t) {
  const previous = globalThis.document;
  const doc = fakeDocument();
  globalThis.document = doc;
  t.after(() => { globalThis.document = previous; });
  const log = doc.createElement('div');
  Object.assign(log, { scrollHeight: 0, scrollTop: 0, clientHeight: 0 });
  const render = chat.createLogRenderer(log, { doc, labels: {}, caret: true });
  let state = chat.INITIAL_STATE;
  const send = (event) => {
    state = chat.applyEvent(state, event);
    render(state.rows);
    return log.childNodes[0];
  };
  return { log, send };
}

test('streamed text is appended to the same row, so a selection in it stays', (t) => {
  const { send } = stream(t);
  const row = send({ seq: 1, kind: 'assistant_delta', text: 'Hello' });
  const host = row.querySelector('.tm-text');
  const textNode = host.firstChild;
  assert.equal(send({ seq: 2, kind: 'assistant_delta', text: ', world' }), row);
  assert.equal(host.firstChild, textNode);
  assert.equal(textNode.data, 'Hello, world');
  assert.deepEqual(textNode.calls, ['append']);
  assert.notEqual(host.querySelector('.qw-caret'), null);
});

test('the final text keeps the row and drops the caret', (t) => {
  const { send } = stream(t);
  const row = send({ seq: 1, kind: 'assistant_delta', text: 'Hello' });
  assert.equal(send({ seq: 2, kind: 'assistant', text: 'Hello' }), row);
  assert.equal(row.querySelector('.qw-caret'), null);
  assert.equal(row.querySelector('.tm-text').textContent, 'Hello');
});

test('a final text that differs replaces the words in the same row', (t) => {
  const { send } = stream(t);
  const row = send({ seq: 1, kind: 'assistant_delta', text: 'key sk-abc' });
  send({ seq: 2, kind: 'assistant', text: 'key [REDACTED]' });
  assert.equal(row.querySelector('.tm-text').textContent, 'key [REDACTED]');
});
