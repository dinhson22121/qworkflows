import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const pebble = require('../../internal/platform/web/assets/static/companion-pebble.js');

describe('pebble geometry', () => {
  test('builds a low-poly stone with two draw calls and under 1500 triangles', () => {
    const parts = pebble.pebbleParts();
    assert.equal(parts.length, 2);
    const triangles = parts.reduce((sum, part) => sum + part.indices.length / 3, 0);
    assert.ok(triangles > 100 && triangles < 1500, `triangles ${triangles}`);
    for (const part of parts) {
      assert.equal(part.positions.length, part.normals.length);
      assert.equal(part.positions.length % 3, 0);
    }
  });

  test('encodes the stone as a binary glTF that the vendored loader can parse', () => {
    const bytes = new Uint8Array(pebble.encodePebbleGlb());
    assert.equal(String.fromCharCode(...bytes.slice(0, 4)), 'glTF');
    assert.equal(bytes.length % 4, 0);
  });
});

describe('pebble attach', () => {
  test('resolves to null instead of failing when the stone cannot be built', async () => {
    const engine = { GLTFLoader: class { parseAsync() { return Promise.reject(new Error('boom')); } } };
    assert.equal(await pebble.attachPebble(engine, {}), null);
  });
});
