import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { createHistoryController } = require('../../internal/platform/web/assets/static/history.js');

function dayForm(defaultValue = '') {
  const listeners = {};
  const form = { submits: 0, addEventListener: (type, fn) => { listeners[type] = fn; }, requestSubmit() { this.submits += 1; } };
  const input = { tagName: 'INPUT', type: 'date', value: defaultValue, defaultValue, validity: { badInput: false } };
  createHistoryController({ document: { getElementById: () => form, addEventListener() {} } }).start();
  const fire = (type, extra = {}) => listeners[type]?.({ target: input, ...extra });
  return { form, input, fire };
}

describe('the day field in History', () => {
  test('submits at once when the date comes from the picker, also when it is cleared', () => {
    const h = dayForm();
    h.input.value = '2026-12-25';
    h.fire('change');
    assert.equal(h.form.submits, 1);
    h.input.value = '';
    h.input.defaultValue = '2026-12-25';
    h.fire('change');
    assert.equal(h.form.submits, 2);
  });

  test('waits for the person to leave the field while the date is typed', () => {
    const h = dayForm('2026-12-20');
    h.fire('keydown', { key: '2' });
    h.input.value = '2026-12-02';
    h.fire('change');
    assert.equal(h.form.submits, 0);
    h.fire('focusout');
    assert.equal(h.form.submits, 1);
  });

  test('never submits a half typed date, and not an untouched one', () => {
    const h = dayForm('2026-12-20');
    h.fire('focusout');
    h.fire('keydown', { key: 'Backspace' });
    h.input.value = '';
    h.input.validity.badInput = true;
    h.fire('change');
    h.fire('focusout');
    assert.equal(h.form.submits, 0);
  });

  test('clearing the field by keyboard removes the filter on leaving', () => {
    const h = dayForm('2026-12-20');
    h.fire('keydown', { key: 'Delete' });
    h.input.value = '';
    h.fire('change');
    h.fire('focusout');
    assert.equal(h.form.submits, 1);
  });

  test('using the pointer again after typing goes back to submitting at once', () => {
    const h = dayForm('2026-12-20');
    h.fire('keydown', { key: '1' });
    h.fire('pointerdown');
    h.input.value = '2026-12-01';
    h.fire('change');
    assert.equal(h.form.submits, 1);
  });
});
