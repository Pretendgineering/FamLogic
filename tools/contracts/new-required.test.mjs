import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';

const run = (base, next) => {
  const dir = mkdtempSync(join(tmpdir(), 'newreq-'));
  writeFileSync(join(dir, 'a.yaml'), base);
  writeFileSync(join(dir, 'b.yaml'), next);
  return spawnSync('node', [new URL('./new-required.mjs', import.meta.url).pathname, join(dir, 'a.yaml'), join(dir, 'b.yaml')], { encoding: 'utf8' });
};
const doc = (req, extra = '') => `components:\n  schemas:\n    Poll:\n${extra}      required: [${req}]\n      properties: {id: {type: string}}\n`;

test('a new optional field passes, a new required one fails', () => {
  assert.equal(run(doc('id'), doc('id')).status, 0);
  const bad = run(doc('id'), doc('id, sentTo'));
  assert.equal(bad.status, 1);
  assert.match(bad.stderr, /Poll: sentTo/);
});
test('a brand new schema and an explicit allowance pass', () => {
  assert.equal(run('components:\n  schemas: {}\n', doc('id')).status, 0);
  assert.equal(run(doc('id'), doc('id, sentTo', '      x-allow-new-required: "needed"\n')).status, 0);
});
