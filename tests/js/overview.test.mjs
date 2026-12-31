import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createOverviewController } = require('../../internal/platform/web/assets/static/overview.js');
const { syncRegions } = require('../../internal/platform/web/assets/static/live.js');

test('overview controller starts without error', () => {
  assert.doesNotThrow(() => createOverviewController().start());
});

test('live updates refresh the totals and the insight box outside the live region', () => {
  const asked = [];
  const doc = { getElementById: (id) => { asked.push(id); return null; } };

  syncRegions(doc, doc);

  assert.ok(asked.includes('ov-head-totals'));
  assert.ok(asked.includes('ov-insight'));
});
