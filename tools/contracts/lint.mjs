// Lints the contracts: OpenAPI through Redocly, the YAML catalogs and the
// example schemas through Ajv. Run from tools/contracts (pnpm run lint).
import { readFileSync, readdirSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import Ajv from 'ajv';
import { parse } from 'yaml';
import { loadCapabilities } from './capabilities.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../contracts');
const read = (p) => readFileSync(path.join(root, p), 'utf8');
let failed = false;
const fail = (msg) => { console.error(`FAIL ${msg}`); failed = true; };

// The capability catalog is assembled from contracts/capabilities/ (see capabilities.mjs).
let capsLoaded;
function loadCaps() {
  if (!capsLoaded) {
    capsLoaded = loadCapabilities(path.join(root, 'capabilities'));
    for (const p of capsLoaded.problems) fail(p);
    const validate = new Ajv({ allErrors: true, strict: true }).compile(JSON.parse(read('schemas/capabilities.schema.json')));
    if (!validate(capsLoaded.catalog)) fail(`capabilities: ${new Ajv().errorsText(validate.errors)}`);
  }
  return capsLoaded.catalog;
}

const redocly = spawnSync('pnpm', ['exec', 'redocly', 'lint', '--config', path.join(root, '../tools/contracts/redocly.yaml'), path.join(root, 'openapi.yaml')], { stdio: 'inherit', env: { ...process.env, REDOCLY_TELEMETRY: 'off' } });
if (redocly.status !== 0) fail('openapi.yaml does not pass Redocly lint');

const ajv = new Ajv({ allErrors: true, strict: true });
for (const [file, schema] of [
  ['settings.yaml', 'schemas/settings.schema.json'],
  ['tiles.yaml', 'schemas/tiles.schema.json'],
  ['home-templates.yaml', 'schemas/home-templates.schema.json'],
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
// Home templates: unique ids, and every suggestion names a real template and a real preset.
{
  const t = parse(read('home-templates.yaml'));
  const tids = t.templates.map((x) => x.id);
  if (new Set(tids).size !== tids.length) fail('home-templates.yaml has a duplicate template id');
  const presets = new Set(loadCaps().presets.map((p) => p.id));
  for (const [preset, tpl] of Object.entries(t.suggest)) {
    if (!presets.has(preset)) fail(`home-templates.yaml suggests for unknown preset ${preset}`);
    if (!tids.includes(tpl)) fail(`home-templates.yaml suggests unknown template ${tpl}`);
  }
}
// Capability ids are unique.
const ids = loadCaps().actions.map((a) => a.id);
if (new Set(ids).size !== ids.length) fail('the capability catalog has a duplicate action id');

// Areas and presets only use known actions and areas, and a preset never
// grants manage_area or operate_device (03I).
{
  const cat = loadCaps();
  const actions = new Set(cat.actions.map((a) => a.id));
  const areas = new Map(cat.areas.map((a) => [a.id, new Set(a.actions)]));
  if (areas.size !== cat.areas.length) fail('the capability catalog has a duplicate area id');
  for (const a of cat.areas) for (const x of a.actions) if (!actions.has(x)) fail(`area ${a.id}: unknown action ${x}`);
  const presetIds = cat.presets.map((p) => p.id);
  if (new Set(presetIds).size !== presetIds.length) fail('the capability catalog has a duplicate preset id');
  for (const p of cat.presets) for (const [area, list] of Object.entries(p.grants)) {
    if (!areas.has(area)) { fail(`preset ${p.id}: unknown area ${area}`); continue; }
    for (const x of list) {
      if (!areas.get(area).has(x)) fail(`preset ${p.id}: ${area} has no action ${x}`);
      if (x === 'manage_area' || x === 'operate_device') fail(`preset ${p.id}: presets never grant ${x}`);
    }
  }
}

if (failed) process.exit(1);
console.log('contracts lint passed');
