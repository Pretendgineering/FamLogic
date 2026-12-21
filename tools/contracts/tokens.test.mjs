// Every text pair in every theme meets 4.5:1 and every theme has the same tokens.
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

for (const [name, theme] of Object.entries(t.themes)) {
  for (const [fg, bg] of t['text-pairs']) {
    test(`${name}: ${fg} on ${bg} is at least 4.5:1`, () => {
      const r = ratio(theme[fg], theme[bg]);
      assert.ok(r >= 4.5, `${name} ${fg}/${bg} is ${r.toFixed(2)}`);
    });
  }
}
test('every theme defines the same tokens', () => {
  const keys = Object.keys(t.themes.light).sort().join();
  for (const th of Object.values(t.themes)) assert.equal(Object.keys(th).sort().join(), keys);
});
test('controls meet the proposed minimums', () => {
  assert.ok(t.modes.standard['control-min'] >= 48);
  assert.ok(t.modes.easy['control-min'] >= 56);
});
