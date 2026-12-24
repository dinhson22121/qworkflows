import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const STATIC = new URL('../../internal/platform/web/assets/static/', import.meta.url);

function element() {
  return { dataset: {}, classList: { toggle() {} }, addEventListener() {}, setAttribute() {}, querySelectorAll: () => [] };
}

function runWithDeniedStorage(file) {
  const listeners = [];
  const document = {
    title: 'qworkflows',
    getElementById: () => element(),
    querySelectorAll: () => [],
    addEventListener: (type) => listeners.push(type),
  };
  const window = {
    document,
    fetch: () => new Promise(() => {}),
    addEventListener() {},
    setInterval: () => 0,
    location: { search: '' },
  };
  Object.defineProperty(window, 'localStorage', {
    get() {
      throw new Error('denied');
    },
  });
  const source = readFileSync(new URL(file, STATIC), 'utf8');
  new Function('globalThis', 'window', 'document', 'module', source)(window, window, document, undefined);
  return listeners;
}

describe('pages with storage denied', () => {
  test('alerts still start', () => {
    assert.ok(runWithDeniedStorage('alerts.js').includes('visibilitychange'));
  });

  test('the workspace still binds its keys', () => {
    assert.ok(runWithDeniedStorage('workspace.js').includes('keydown'));
  });
});
