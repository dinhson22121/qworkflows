import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const path = '../../internal/platform/web/assets/static/stream.js';

function sharedStream() {
  delete require.cache[require.resolve(path)];
  const sources = [];
  const probes = [];
  const env = {
    EventSource: class {
      constructor() { this.listeners = {}; sources.push(this); }
      addEventListener(type, fn) { this.listeners[type] = fn; }
      close() {}
    },
    fetch: () => {},
    QWSession: { probeSession: (fetchFn, win) => probes.push(win) },
  };
  const stream = require(path).shared(env);
  return { env, stream, sources, probes };
}

test('a failing shared stream asks whether the session ended, whoever listens', () => {
  const h = sharedStream();
  h.sources[0].listeners.error({});
  assert.deepEqual(h.probes, [h.env]);
});
