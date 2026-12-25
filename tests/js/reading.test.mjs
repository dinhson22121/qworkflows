import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const reading = require('../../internal/platform/web/assets/static/reading.js');

test('reading progress formats percent and toggles hidden', () => {
  const el = {
    hidden: true,
    textContent: '',
    dataset: { pattern: 'Still reading older conversations, %d%%' },
  };

  reading.applyReadingProgress(el, { active: true, percent: 42 });
  assert.equal(el.hidden, false);
  assert.equal(el.textContent, 'Still reading older conversations, 42%');

  reading.applyReadingProgress(el, { active: false, percent: 100 });
  assert.equal(el.hidden, true);
  assert.equal(el.textContent, '');
});

test('reading progress formats Vietnamese pattern', () => {
  const el = {
    hidden: true,
    textContent: '',
    dataset: { pattern: 'Đang đọc các hội thoại cũ hơn, %d%%' },
  };

  reading.applyReadingProgress(el, { active: true, percent: 7 });
  assert.equal(el.hidden, false);
  assert.equal(el.textContent, 'Đang đọc các hội thoại cũ hơn, 7%');
});
