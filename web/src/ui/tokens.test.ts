import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// A screen that names a design token that does not exist silently loses its
// border, colour or spacing. This catches it before anyone has to look.
const src = join(__dirname, '..');

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? files(p) : /\.(svelte|css|ts)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : [];
  });
}

describe('design tokens', () => {
  it('every var(--name) used in the web app is defined somewhere', () => {
    const all = files(src);
    const text = new Map(all.map((f) => [f, readFileSync(f, 'utf8')]));
    const defined = new Set<string>();
    for (const t of text.values()) for (const m of t.matchAll(/(--[a-z0-9-]+)\s*:/g)) defined.add(m[1]);
    const missing: string[] = [];
    for (const [f, t] of text) {
      for (const m of t.matchAll(/var\((--[a-z0-9-]+)/g)) {
        // A name that ends in a dash is built at run time (for example --ev-).
        if (!defined.has(m[1]) && !m[1].endsWith('-')) missing.push(`${f.slice(src.length + 1)}: ${m[1]}`);
      }
    }
    expect([...new Set(missing)]).toEqual([]);
  });
});
