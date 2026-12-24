import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { createDocument, el, svgEl, XLINK_NS, SVG_NS } from './fake_dom.mjs';

const require = createRequire(import.meta.url);
const patch = require('../../internal/platform/web/assets/static/patch.js');

function parentWith(doc, children) {
  return el(doc, 'DIV', {}, children);
}

function patched(build, next) {
  const doc = createDocument();
  const current = parentWith(doc, build(doc));
  const nextDoc = createDocument();
  const target = parentWith(nextDoc, next(nextDoc));
  const before = doc.stats.mutations;
  const ops = patch.patchChildren(current, target);
  return { doc, current, ops, mutations: doc.stats.mutations - before };
}

describe('patchChildren', () => {
  test('performs no DOM operation when the trees are equal', () => {
    const result = patched(
      (doc) => [el(doc, 'P', { class: 'a' }, ['hi']), el(doc, 'UL', {}, [el(doc, 'LI', {}, ['x'])])],
      (doc) => [el(doc, 'P', { class: 'a' }, ['hi']), el(doc, 'UL', {}, [el(doc, 'LI', {}, ['x'])])],
    );

    assert.equal(result.ops, 0);
    assert.equal(result.mutations, 0);
  });

  test('changes exactly one node when only one text value differs and keeps its identity', () => {
    const doc = createDocument();
    const text = doc.createText('old');
    const current = parentWith(doc, [el(doc, 'P', {}, [text, 'kept'])]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'P', {}, ['new', 'kept'])]);
    const before = doc.stats.mutations;

    const ops = patch.patchChildren(current, target);

    assert.equal(ops, 1);
    assert.equal(current.childNodes[0].childNodes[0], text);
    assert.equal(text.nodeValue, 'new');
    assert.equal(doc.stats.mutations - before, 1);
  });

  test('inserts a new node without rebuilding the existing ones', () => {
    const doc = createDocument();
    const first = el(doc, 'LI', { id: 'a' }, ['a']);
    const second = el(doc, 'LI', { id: 'b' }, ['b']);
    const current = parentWith(doc, [first, second]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'LI', { id: 'x' }, ['x']), el(nextDoc, 'LI', { id: 'a' }, ['a']), el(nextDoc, 'LI', { id: 'b' }, ['b'])]);

    patch.patchChildren(current, target);

    assert.equal(current.childNodes.length, 3);
    assert.equal(current.childNodes[1], first);
    assert.equal(current.childNodes[2], second);
    assert.equal(current.childNodes[0].getAttribute('id'), 'x');
  });

  test('removes a missing node and keeps the rest by identity', () => {
    const doc = createDocument();
    const keep = el(doc, 'LI', { id: 'keep' }, ['k']);
    const current = parentWith(doc, [el(doc, 'LI', { id: 'gone' }, ['g']), keep]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'LI', { id: 'keep' }, ['k'])]);

    patch.patchChildren(current, target);

    assert.deepEqual(current.childNodes, [keep]);
  });

  test('reorders keyed children and keeps the node identity of each', () => {
    const doc = createDocument();
    const a = el(doc, 'LI', { 'data-agent-id': 'a' }, ['a']);
    const b = el(doc, 'LI', { 'data-agent-id': 'b' }, ['b']);
    const c = el(doc, 'LI', { 'data-agent-id': 'c' }, ['c']);
    const current = parentWith(doc, [a, b, c]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, ['c', 'a', 'b'].map((id) => el(nextDoc, 'LI', { 'data-agent-id': id }, [id])));

    patch.patchChildren(current, target);

    assert.deepEqual(current.childNodes.map((node) => node.getAttribute('data-agent-id')), ['c', 'a', 'b']);
    assert.equal(current.childNodes[0], c);
    assert.equal(current.childNodes[1], a);
    assert.equal(current.childNodes[2], b);
  });

  test('matches links by href and keeps the node that holds focus', () => {
    const doc = createDocument();
    const first = el(doc, 'A', { href: '/one' }, ['one']);
    const second = el(doc, 'A', { href: '/two' }, ['two']);
    const current = parentWith(doc, [first, second]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'A', { href: '/two' }, ['two']), el(nextDoc, 'A', { href: '/one' }, ['one'])]);

    patch.patchChildren(current, target);

    assert.equal(current.childNodes[0], second);
    assert.equal(current.childNodes[1], first);
  });

  test('removes an attribute that is gone from the next tree', () => {
    const result = patched(
      (doc) => [el(doc, 'P', { class: 'a', title: 't' })],
      (doc) => [el(doc, 'P', { class: 'a' })],
    );

    assert.equal(result.current.childNodes[0].hasAttribute('title'), false);
    assert.equal(result.ops, 1);
  });

  test('updates a changed attribute on the same element without replacing it', () => {
    const doc = createDocument();
    const node = el(doc, 'SPAN', { class: 'ws-agent' });
    const current = parentWith(doc, [node]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'SPAN', { class: 'ws-agent is-running' })]);

    patch.patchChildren(current, target);

    assert.equal(current.childNodes[0], node);
    assert.equal(node.getAttribute('class'), 'ws-agent is-running');
  });

  test('keeps the details open state the user set, and the key-matched identity', () => {
    const doc = createDocument();
    const details = el(doc, 'DETAILS', { 'data-details-key': 'audit', open: '' }, ['old']);
    const current = parentWith(doc, [details]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'DETAILS', { 'data-details-key': 'audit' }, ['new'])]);

    patch.patchChildren(current, target);

    assert.equal(current.childNodes[0], details);
    assert.equal(details.hasAttribute('open'), true);
    assert.equal(details.textContent, 'new');
  });

  test('keeps an input value and checked state that the user or a script owns', () => {
    const doc = createDocument();
    const input = el(doc, 'INPUT', { name: 'q', value: 'typed', checked: '' });
    input.value = 'typed by user';
    const current = parentWith(doc, [input]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'INPUT', { name: 'q', value: 'server', class: 'x' })]);

    patch.patchChildren(current, target);

    assert.equal(current.childNodes[0], input);
    assert.equal(input.value, 'typed by user');
    assert.equal(input.getAttribute('value'), 'typed');
    assert.equal(input.hasAttribute('checked'), true);
    assert.equal(input.getAttribute('class'), 'x');
  });

  test('keeps the namespace of SVG elements and of xlink attributes', () => {
    const doc = createDocument();
    const use = svgEl(doc, 'use', { 'xlink:href': '#a' });
    const current = parentWith(doc, [svgEl(doc, 'svg', {}, [use])]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [svgEl(nextDoc, 'svg', {}, [svgEl(nextDoc, 'use', { 'xlink:href': '#b' })])]);

    patch.patchChildren(current, target);

    const patchedUse = current.childNodes[0].childNodes[0];
    assert.equal(patchedUse, use);
    assert.equal(current.childNodes[0].namespaceURI, SVG_NS);
    assert.equal(patchedUse.getAttributeNS(XLINK_NS, 'href'), '#b');
  });

  test('falls back to position for duplicated keys and updates each in place', () => {
    const doc = createDocument();
    const first = el(doc, 'LI', { id: 'dup' }, ['x']);
    const second = el(doc, 'LI', { id: 'dup' }, ['y']);
    const current = parentWith(doc, [first, second]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'LI', { id: 'dup' }, ['x2']), el(nextDoc, 'LI', { id: 'dup' }, ['y2'])]);

    patch.patchChildren(current, target);

    assert.equal(current.childNodes[0], first);
    assert.equal(current.childNodes[1], second);
    assert.deepEqual(current.childNodes.map((node) => node.textContent), ['x2', 'y2']);
  });

  test('leaves a data-live-keep element untouched as a whole', () => {
    const doc = createDocument();
    const canvas = el(doc, 'DIV', { 'data-live-keep': '', id: 'stage' }, ['mounted']);
    const current = parentWith(doc, [canvas]);
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'DIV', { 'data-live-keep': '', id: 'stage', class: 'changed' }, ['server'])]);
    const before = doc.stats.mutations;

    patch.patchChildren(current, target);

    assert.equal(current.childNodes[0], canvas);
    assert.equal(canvas.textContent, 'mounted');
    assert.equal(canvas.hasAttribute('class'), false);
    assert.equal(doc.stats.mutations, before);
  });

  test('moves the focused node out of the document only when it is reordered', () => {
    const doc = createDocument();
    const input = el(doc, 'INPUT', { 'data-focus-key': 'q' });
    const link = el(doc, 'A', { href: '/x' }, ['x']);
    const current = parentWith(doc, [input, link]);
    doc.body.appendChild(current);
    doc.activeElement = link;
    const nextDoc = createDocument();
    const target = parentWith(nextDoc, [el(nextDoc, 'A', { href: '/x' }, ['x']), el(nextDoc, 'INPUT', { 'data-focus-key': 'q' })]);

    patch.patchChildren(current, target);

    assert.equal(doc.activeElement, null);
    assert.equal(current.childNodes[0], link);
  });

  test('returns the number of operations it applied', () => {
    const result = patched(
      (doc) => [el(doc, 'P', {}, ['a'])],
      (doc) => [el(doc, 'P', {}, ['b']), el(doc, 'P', {}, ['c'])],
    );

    assert.equal(result.ops, result.mutations);
    assert.equal(result.current.childNodes.length, 2);
  });
});

describe('announceRefresh', () => {
  test('dispatches one qw:refreshed event on the document', () => {
    const doc = createDocument();
    const types = [];
    doc.addEventListener('qw:refreshed', (event) => types.push(event.type));

    patch.announceRefresh(doc);

    assert.deepEqual(types, ['qw:refreshed']);
  });
});
