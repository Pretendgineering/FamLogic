// Fails when a change makes a field of an existing API schema newly required.
//
// The Android clients are generated from contracts/openapi.yaml, and their tests
// build the generated models by hand. A newly required field is a new required
// constructor argument, so it breaks every test helper that builds that model,
// including ones in pull requests that are open at the same time and so were
// green when they were written. A new field is added as optional instead (the
// generated models give it a null default) and the client treats a missing value
// as empty. A schema that really must grow a required field says why on itself:
//   x-allow-new-required: "reason"
//
// Usage: node new-required.mjs <base openapi.yaml> <new openapi.yaml>
import { readFileSync } from 'node:fs';
import { parse } from 'yaml';

const [basePath, newPath] = process.argv.slice(2);
if (!basePath || !newPath) {
  console.error('usage: node new-required.mjs <base openapi.yaml> <new openapi.yaml>');
  process.exit(2);
}
const schemas = (path) => parse(readFileSync(path, 'utf8'))?.components?.schemas ?? {};
const before = schemas(basePath);
const after = schemas(newPath);

const problems = [];
for (const [name, s] of Object.entries(after)) {
  const old = before[name];
  if (!old || s?.['x-allow-new-required']) continue; // a brand new schema is free to start with required fields
  const was = new Set(old.required ?? []);
  const added = (s.required ?? []).filter((f) => !was.has(f));
  if (added.length) problems.push(`${name}: ${added.join(', ')}`);
}
if (problems.length) {
  console.error('These existing API schemas gained required fields:');
  for (const p of problems) console.error(`  ${p}`);
  console.error('Make the new field optional (leave it out of `required`); the Android models then default it and no test helper breaks.');
  console.error('If it truly must be required, add `x-allow-new-required: "<why>"` to the schema.');
  process.exit(1);
}
console.log('no existing schema gained a required field');
