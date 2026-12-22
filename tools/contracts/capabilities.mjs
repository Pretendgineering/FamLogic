// Builds the one capability catalog from contracts/capabilities/: actions.yaml,
// presets.yaml and one file per area under areas/ (each area file also holds
// what every preset gets in that area). Splitting it this way means a module that
// adds an area adds a file and nothing else, so separate slices never conflict.
import { readFileSync, readdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';

export function loadCapabilities(dir) {
  const read = (f) => parse(readFileSync(path.join(dir, f), 'utf8'));
  const actions = read('actions.yaml');
  const presets = read('presets.yaml');
  const files = readdirSync(path.join(dir, 'areas')).filter((n) => n.endsWith('.yaml'));
  const areas = files.map((f) => ({ file: f, ...read(`areas/${f}`) }));
  const problems = [];
  const presetIds = new Set(presets.presets.map((p) => p.id));
  for (const a of areas) {
    if (a.file !== `${a.id}.yaml`) problems.push(`areas/${a.file}: the file is named for the area id ${a.id}`);
    if (!Number.isInteger(a.order)) problems.push(`areas/${a.file}: order must be a whole number`);
    for (const p of Object.keys(a.grants ?? {})) if (!presetIds.has(p)) problems.push(`areas/${a.file}: grants for unknown preset ${p}`);
  }
  areas.sort((x, y) => x.order - y.order || x.id.localeCompare(y.id));
  const orders = areas.map((a) => a.order);
  if (new Set(orders).size !== orders.length) problems.push('two area files share the same order number');
  return {
    problems,
    catalog: {
      version: actions.version,
      actions: actions.actions,
      areas: areas.map(({ id, label, actions }) => ({ id, label, actions })),
      presets: presets.presets.map((p) => ({
        ...p,
        grants: Object.fromEntries(areas.filter((a) => a.grants?.[p.id]).map((a) => [a.id, a.grants[p.id]])),
      })),
    },
  };
}
