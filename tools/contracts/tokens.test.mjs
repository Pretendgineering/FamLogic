// Every text pair in every theme and scheme meets its contrast target (7:1 for
// High contrast), and every scheme defines the same tokens.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { parse } from 'yaml';

const t = parse(readFileSync(new URL('../../contracts/design/tokens.yaml', import.meta.url), 'utf8'));
const lin = (c) => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
const lum = (h) => {
  const n = parseInt(h.slice(1), 16);
  return 0.2126 * lin(n >> 16) + 0.7152 * lin((n >> 8) & 255) + 0.0722 * lin(n & 255);
};
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };

test('twelve themes', () => assert.equal(Object.keys(t.themes).length, 12));
test('the owner-designated last theme stays last', () => assert.equal(Object.keys(t.themes).at(-1), 'hannah'));

const keys = Object.keys(Object.values(t.themes)[0].light).sort().join();
for (const [id, theme] of Object.entries(t.themes)) {
  test(`${id}: has a name, a child name and a description`, () => {
    for (const k of ['name', 'child-name', 'description']) assert.ok(theme[k], k);
  });
  for (const scheme of ['light', 'dark']) {
    const v = theme[scheme];
    test(`${id}/${scheme}: same tokens as every other scheme`, () => assert.equal(Object.keys(v).sort().join(), keys));
    const need = id === 'contrast' ? 7 : 4.5;
    for (const [fg, bg] of t['text-pairs']) {
      test(`${id}/${scheme}: ${fg} on ${bg} is at least ${need}:1`, () => {
        const r = ratio(v[fg], v[bg]);
        assert.ok(r >= need, `${id} ${scheme} ${fg}/${bg} is ${r.toFixed(2)}`);
      });
    }
  }
}
test('controls meet the proposed minimums', () => {
  assert.ok(t.modes.standard['control-min'] >= 48);
  assert.ok(t.modes.easy['control-min'] >= 56);
});

// Event colours mark things; they never carry text, so the bar is 3:1 (WCAG 1.4.11) against
// the page and card of every theme in the scheme they are drawn in.
test('the event colours are the calendar palette', () =>
  assert.deepEqual(Object.keys(t['event-colors']), ['red', 'orange', 'yellow', 'green', 'teal', 'blue', 'indigo', 'purple', 'pink', 'brown', 'gray']));
for (const [name, c] of Object.entries(t['event-colors'])) {
  for (const scheme of ['light', 'dark']) {
    for (const [id, theme] of Object.entries(t.themes)) {
      for (const surface of ['bg', 'surface']) {
        test(`event colour ${name}/${scheme} on ${id} ${surface} is at least 3:1`, () => {
          const r = ratio(c[scheme], theme[scheme][surface]);
          assert.ok(r >= 3, `${name} ${scheme} on ${id} ${surface} is ${r.toFixed(2)}`);
        });
      }
    }
  }
}
