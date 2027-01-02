import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createDevicesController } = require('../../internal/platform/web/assets/static/devices.js');

function fakeDocument(elements = {}) {
  const listeners = {};
  return {
    listeners,
    getElementById: (id) => elements[id] ?? null,
    addEventListener: (type, fn) => {
      listeners[type] = fn;
    },
  };
}

test('copy button writes the command text and shows the copied label', async () => {
  const written = [];
  const doc = fakeDocument({ 'dev-commands': { textContent: 'Import-Certificate' } });
  const env = { document: doc, navigator: { clipboard: { writeText: async (text) => written.push(text) } }, confirm: () => true };
  const controller = createDevicesController(env);
  const button = { dataset: { copy: 'dev-commands', copied: 'Copied' }, textContent: 'Copy' };

  const ok = await controller.copyText(button);

  assert.equal(ok, true);
  assert.deepEqual(written, ['Import-Certificate']);
  assert.equal(button.textContent, 'Copied');
});

test('copy reports failure when the clipboard is refused', async () => {
  const doc = fakeDocument({ 'dev-commands': { textContent: 'x' } });
  const env = { document: doc, navigator: { clipboard: { writeText: async () => Promise.reject(new Error('denied')) } }, confirm: () => true };
  const button = { dataset: { copy: 'dev-commands' }, textContent: 'Copy' };

  assert.equal(await createDevicesController(env).copyText(button), false);
  assert.equal(button.textContent, 'Copy');
});

test('copy does nothing when the source is missing', async () => {
  const env = { document: fakeDocument(), navigator: { clipboard: { writeText: async () => {} } }, confirm: () => true };

  assert.equal(await createDevicesController(env).copyText({ dataset: { copy: 'missing' } }), false);
});

test('removal asks for confirmation and is cancelled when declined', () => {
  let prevented = false;
  const env = { document: fakeDocument(), confirm: (message) => message === 'Sure?' ? false : true };
  const form = { dataset: { confirm: 'Sure?' } };
  const controller = createDevicesController(env);

  controller.onSubmit({ target: { closest: () => form }, preventDefault: () => { prevented = true; } });

  assert.equal(prevented, true);
});

test('submit without a confirm attribute goes ahead', () => {
  let prevented = false;
  const controller = createDevicesController({ document: fakeDocument(), confirm: () => false });

  controller.onSubmit({ target: { closest: () => null }, preventDefault: () => { prevented = true; } });

  assert.equal(prevented, false);
});

test('click on a copy button is handled, other clicks are ignored', () => {
  let prevented = false;
  const controller = createDevicesController({ document: fakeDocument(), navigator: {}, confirm: () => true });

  controller.onClick({ target: { closest: () => null }, preventDefault: () => {} });
  controller.onClick({ target: { closest: () => ({ dataset: { copy: 'none' }, textContent: '' }) }, preventDefault: () => { prevented = true; } });

  assert.equal(prevented, true);
});

test('start registers click and submit listeners', () => {
  const doc = fakeDocument();
  createDevicesController({ document: doc, confirm: () => true }).start();

  assert.equal(typeof doc.listeners.click, 'function');
  assert.equal(typeof doc.listeners.submit, 'function');
});
