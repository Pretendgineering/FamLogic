/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest';

// A screen that names a design token that does not exist silently loses its
// border, colour or spacing. This catches it before anyone has to look.
const sources = import.meta.glob<string>('../**/*.{svelte,css}', { query: '?raw', import: 'default', eager: true });

describe('design tokens', () => {
  it('every var(--name) used in the web app is defined somewhere', () => {
    const defined = new Set<string>();
    for (const t of Object.values(sources)) for (const m of t.matchAll(/(--[a-z0-9-]+)\s*:/g)) defined.add(m[1]);
    const missing: string[] = [];
    for (const [f, t] of Object.entries(sources)) {
      for (const m of t.matchAll(/var\((--[a-z0-9-]+)/g)) {
        // A name that ends in a dash is built at run time (for example --ev-).
        if (!defined.has(m[1]) && !m[1].endsWith('-')) missing.push(`${f}: ${m[1]}`);
      }
    }
    expect([...new Set(missing)]).toEqual([]);
    expect(defined.size).toBeGreaterThan(20);
  });
});
