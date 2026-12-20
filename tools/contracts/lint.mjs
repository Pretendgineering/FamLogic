// Lints the contracts: OpenAPI through Redocly, the YAML catalogs and the
// example schemas through Ajv. Run from tools/contracts (pnpm run lint).
import { readFileSync, readdirSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import Ajv from 'ajv';
import { parse } from 'yaml';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../contracts');
const read = (p) => readFileSync(path.join(root, p), 'utf8');
let failed = false;
const fail = (msg) => { console.error(`FAIL ${msg}`); failed = true; };

const redocly = spawnSync('pnpm', ['exec', 'redocly', 'lint', '--config', path.join(root, '../tools/contracts/redocly.yaml'), path.join(root, 'openapi.yaml')], { stdio: 'inherit', env: { ...process.env, REDOCLY_TELEMETRY: 'off' } });
if (redocly.status !== 0) fail('openapi.yaml does not pass Redocly lint');

const ajv = new Ajv({ allErrors: true, strict: true });
for (const [file, schema] of [
  ['capabilities.yaml', 'schemas/capabilities.schema.json'],
  ['settings.yaml', 'schemas/settings.schema.json'],
  ['tiles.yaml', 'schemas/tiles.schema.json'],
]) {
  const validate = ajv.compile(JSON.parse(read(schema)));
  if (!validate(parse(read(file)))) fail(`${file}: ${ajv.errorsText(validate.errors)}`);
}
// Every JSON schema under records/ and events/ must itself compile.
for (const dir of ['records', 'events']) {
  for (const f of readdirSync(path.join(root, dir)).filter((n) => n.endsWith('.json'))) {
    try { new Ajv({ strict: true }).compile(JSON.parse(read(`${dir}/${f}`))); }
    catch (e) { fail(`${dir}/${f}: ${e.message}`); }
  }
}
// Capability ids are unique.
const ids = parse(read('capabilities.yaml')).actions.map((a) => a.id);
if (new Set(ids).size !== ids.length) fail('capabilities.yaml has a duplicate action id');

if (failed) process.exit(1);
console.log('contracts lint passed');
