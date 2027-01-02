import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { fitBars } = require('../../internal/platform/web/assets/static/overview_models.js');

function chartWith(clientWidth, columns) {
  const props = {};
  return {
    clientWidth,
    dataset: { columns: String(columns) },
    style: { setProperty: (name, value) => { props[name] = value; } },
    props,
  };
}

test('bars take 60 percent of a column slot', () => {
  const chart = chartWith(200, 10);
  fitBars({ querySelectorAll: () => [chart] });
  assert.equal(chart.props['--ov4-bar'], '12px');
});

test('bars are capped at 24 px on wide plots with few columns', () => {
  const chart = chartWith(700, 7);
  fitBars({ querySelectorAll: () => [chart] });
  assert.equal(chart.props['--ov4-bar'], '24px');
});

test('every chart on the page is fitted to its own column count', () => {
  const narrow = chartWith(300, 30);
  const wide = chartWith(600, 7);
  fitBars({ querySelectorAll: (selector) => (selector === '.ov4-mstack' ? [narrow, wide] : []) });
  assert.equal(narrow.props['--ov4-bar'], `${(300 / 30) * 0.6}px`);
  assert.equal(wide.props['--ov4-bar'], '24px');
});
