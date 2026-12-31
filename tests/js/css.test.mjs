import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';

const STATIC = new URL('../../internal/platform/web/assets/static/', import.meta.url);
const GROUPING = /^@(media|supports|container|layer|(-[a-z]+-)?keyframes)\b/;
const IGNORED = /\/\*[\s\S]*?\*\/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g;

function structureErrors(css) {
  const errors = [];
  const stack = [];
  let prelude = '';
  for (const char of css.replace(IGNORED, ' ')) {
    if (char === '{') {
      const parent = stack.at(-1);
      if (parent !== undefined && !GROUPING.test(parent)) errors.push(`"${prelude.trim()}" is nested in "${parent}"`);
      stack.push(prelude.trim());
    } else if (char === '}') {
      if (stack.pop() === undefined) errors.push(`unexpected } after "${prelude.trim()}"`);
    }
    prelude = '{};'.includes(char) ? '' : prelude + char;
  }
  return [...errors, ...stack.map((rule) => `"${rule}" is never closed`)];
}

describe('own stylesheets', () => {
  const files = readdirSync(STATIC).filter((name) => name.endsWith('.css'));

  test('the checker sees an unclosed rule and a rule nested in another', () => {
    assert.equal(structureErrors('.a { color: red; .b { top: 0; }').length, 2);
    assert.equal(structureErrors('@media (min-width: 1px) { .a { top: 0; } }').length, 0);
    assert.equal(structureErrors('.a { top: 0; } }').length, 1);
  });

  for (const name of files) {
    test(`${name} has balanced braces and no nested style rule`, () => {
      assert.deepEqual(structureErrors(readFileSync(new URL(name, STATIC), 'utf8')), []);
    });
  }
});

describe('history cards on a phone', () => {
  test('the task cell is as wide as the card', () => {
    const css = readFileSync(new URL('history.css', STATIC), 'utf8');
    const mobile = css.slice(css.indexOf('@media (max-width: 720px)'));
    assert.match(mobile, /\.hist-cell-task \{[^}]*max-width: none;/);
  });
});

test('history cards on a phone drop the table edge padding from every cell', () => {
  const css = readFileSync(new URL('history.css', STATIC), 'utf8');
  const phone = css.slice(css.indexOf('@media (max-width: 720px)'));
  assert.match(phone, /\.hist-table tbody td:first-child,\s*\.hist-table tbody td:last-child\s*\{\s*padding: 0;/);
});

test('the delegation tree keeps its own height on a phone', () => {
  const css = readFileSync(new URL('workspace_radar.css', STATIC), 'utf8');
  const phone = css.slice(css.indexOf('@media (max-width: 600px)'));
  assert.match(phone, /\.ws-main:not\(\[data-enlarged="graph"\]\) \.ws-graph-scroll \{\s*flex: none;/);
});
