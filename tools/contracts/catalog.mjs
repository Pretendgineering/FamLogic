// Writes the capability catalog as JSON for the server to embed.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';

const [src, dst] = process.argv.slice(2);
const cat = parse(readFileSync(src, 'utf8'));
mkdirSync(path.dirname(dst), { recursive: true });
writeFileSync(dst, JSON.stringify(cat, null, 2) + '\n');
