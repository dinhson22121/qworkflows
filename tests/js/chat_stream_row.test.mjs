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
    dataset: {},
    hidden: false,
    listeners: {},
    set textContent(value) { this.childNodes = value === '' ? [] : [text(String(value))]; },
    get textContent() { return this.childNodes.map((node) => node.textContent).join(''); },
    get firstChild() { return this.childNodes[0] ?? null; },
    get lastElementChild() { return this.childNodes.findLast((node) => node.tagName) ?? null; },
    appendChild(node) { node.parentNode = this; this.childNodes.push(node); return node; },
    append(...nodes) { nodes.forEach((node) => this.appendChild(node)); },
    remove() { this.parentNode.childNodes = this.parentNode.childNodes.filter((node) => node !== this); },
    replaceWith(node) { const list = this.parentNode.childNodes; list[list.indexOf(this)] = node; node.parentNode = this.parentNode; },
    addEventListener(type, fn) { this.listeners[type] = fn; },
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
    get length() { return this.data.length; },
    get textContent() { return this.data; },
    appendData(more) { this.calls.push('append'); this.data += more; },
  });
  return { createElement: make, createTextNode: text, activeElement: null };
}

function useDocument(t) {
  const previous = globalThis.document;
  const doc = fakeDocument();
  globalThis.document = doc;
  t.after(() => { globalThis.document = previous; });
  return doc;
}

function stream(t) {
  const doc = useDocument(t);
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

const chunksOf = (row) => row.querySelector('.tm-text').childNodes;

test('streamed text is appended to the same row, so a selection in it stays', (t) => {
  const { send } = stream(t);
  const row = send({ seq: 1, kind: 'assistant_delta', text: 'Hello' });
  const chunk = chunksOf(row)[0];
  const textNode = chunk.firstChild;
  assert.equal(send({ seq: 2, kind: 'assistant_delta', text: ', world' }), row);
  assert.equal(chunk.firstChild, textNode);
  assert.equal(textNode.data, 'Hello, world');
  assert.deepEqual(textNode.calls, ['append', 'append']);
  assert.notEqual(chunk.querySelector('.qw-caret'), null);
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

const lines = (count) => Array.from({ length: count }, (_, i) => `line ${i} of a long answer\n`);

test('a long answer is split into blocks that end with a line and only the last one grows', (t) => {
  const { send } = stream(t);
  const pieces = lines(600);
  let row;
  pieces.slice(0, 400).forEach((text, i) => { row = send({ seq: i + 1, kind: 'assistant_delta', text }); });
  const closed = chunksOf(row).slice(0, -1).map((chunk) => [chunk.firstChild, chunk.textContent]);
  pieces.slice(400).forEach((text, i) => send({ seq: 401 + i, kind: 'assistant_delta', text }));
  const chunks = chunksOf(row);
  assert.ok(chunks.length > 3);
  assert.equal(chunks.map((chunk) => chunk.textContent).join(''), pieces.join(''));
  assert.ok(chunks.slice(0, -1).every((chunk) => chunk.textContent.endsWith('\n') && chunk.textContent.length < 4100));
  closed.forEach(([node, before], i) => {
    assert.equal(chunks[i].firstChild, node);
    assert.equal(node.data, before);
  });
  assert.equal(row.querySelector('.tm-text').querySelector('.qw-caret').parentNode, chunks.at(-1));
});

test('a long answer that arrives whole is split the same way', (t) => {
  const { send } = stream(t);
  const text = lines(600).join('');
  const chunks = chunksOf(send({ seq: 1, kind: 'assistant', text }));
  assert.ok(chunks.length > 3);
  assert.equal(chunks.map((chunk) => chunk.textContent).join(''), text);
});

test('text without a line break stays in one block, so no break appears that was not there', (t) => {
  const { send } = stream(t);
  const text = 'x'.repeat(20000);
  assert.equal(chunksOf(send({ seq: 1, kind: 'assistant', text })).length, 1);
});

function lead(t, { frames = true } = {}) {
  const doc = useDocument(t);
  const sources = [];
  const previous = globalThis.EventSource;
  globalThis.EventSource = class {
    constructor() { this.listeners = {}; sources.push(this); }
    addEventListener(type, fn) { this.listeners[type] = fn; }
    close() {}
  };
  t.after(() => { globalThis.EventSource = previous; });
  const nodes = { 'chat-log': doc.createElement('div'), 'chat-error': doc.createElement('p'), 'chat-state': doc.createElement('span') };
  let paints = 0;
  Object.assign(nodes['chat-log'], { scrollTop: 0, clientHeight: 0 });
  Object.defineProperty(nodes['chat-log'], 'scrollHeight', { get: () => { paints += 1; return 0; } });
  doc.getElementById = (id) => nodes[id] ?? null;
  doc.querySelector = () => null;
  doc.addEventListener = () => {};
  const queue = [];
  const win = frames ? { requestAnimationFrame: (fn) => queue.push(fn), cancelAnimationFrame: (id) => { queue[id - 1] = null; } } : {};
  chat.bindLead(doc, { labels: {}, leadId: 'l', streamUrl: '/s' }, win);
  let seq = 0;
  return {
    send: (kind, text) => sources[0].listeners.chat({ data: JSON.stringify({ seq: ++seq, kind, text }) }),
    end: () => sources[0].listeners.end({}),
    frame: () => queue.splice(0).forEach((fn) => fn?.()),
    rows: () => nodes['chat-log'].childNodes.map((row) => row.textContent),
    paints: () => paints,
  };
}

test('pieces that arrive in one frame are drawn once, in order', (t) => {
  const h = lead(t);
  ['a', 'b', 'c'].forEach((text) => h.send('assistant_delta', text));
  assert.deepEqual(h.rows(), []);
  h.frame();
  assert.equal(h.rows().length, 1);
  assert.ok(h.rows()[0].endsWith('abc'));
  assert.equal(h.paints(), 2);
});

for (const [name, finish] of [['the final text', (h) => h.send('assistant', 'ab')], ['an error', (h) => h.send('error', 'boom')], ['the end of the stream', (h) => h.end()]]) {
  test(`${name} draws the waiting pieces at once`, (t) => {
    const h = lead(t);
    h.send('assistant_delta', 'a');
    h.send('assistant_delta', 'b');
    finish(h);
    assert.ok(h.rows()[0].endsWith('ab'));
    const drawn = h.paints();
    h.frame();
    assert.equal(h.paints(), drawn);
  });
}

test('without animation frames every piece is drawn as it comes', (t) => {
  const h = lead(t, { frames: false });
  h.send('assistant_delta', 'a');
  assert.ok(h.rows()[0].endsWith('a'));
});
