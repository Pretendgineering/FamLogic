// Writes the capability catalog as JSON for the server to embed.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';
import { statSync } from 'node:fs';
import { loadCapabilities } from './capabilities.mjs';

const [src, dst] = process.argv.slice(2);
let cat;
if (statSync(src).isDirectory()) {
  const r = loadCapabilities(src);
  if (r.problems.length) { console.error(r.problems.join('\n')); process.exit(1); }
  cat = r.catalog;
} else cat = parse(readFileSync(src, 'utf8'));
mkdirSync(path.dirname(dst), { recursive: true });
writeFileSync(dst, JSON.stringify(cat, null, 2) + '\n');
