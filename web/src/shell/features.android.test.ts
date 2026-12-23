/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest';
import { features } from './features';

// The Groups list is the same on web and Android: same parts, same order, same words
// (the Android list says so in its own header). Reading the Android source here makes a
// change to one without the other fail in CI instead of showing up in a walkthrough.
const raw = import.meta.glob('../../../android/core/src/main/kotlin/org/famlogic/core/session/GroupFeatures.kt', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const source = Object.values(raw)[0] ?? '';

function androidParts(): { label: string; hint: string }[] {
  const out: { label: string; hint: string }[] = [];
  for (const m of source.matchAll(/^\s+\w+\("([^"]+)",\s*"([^"]+)"/gm)) out.push({ label: m[1], hint: m[2] });
  return out;
}

describe('Groups parts on web and Android', () => {
  it('reads the Android list', () => {
    expect(androidParts().length).toBeGreaterThan(5);
  });

  it('uses the same labels and hints, in the same order', () => {
    const android = androidParts();
    const web = features.filter((f) => android.some((a) => a.label === f.label)).map((f) => ({ label: f.label, hint: f.hint }));
    expect(android).toEqual(web);
  });

  it('only the web has the parts Android does not carry yet', () => {
    const android = new Set(androidParts().map((a) => a.label));
    // These are web-only on purpose today; when Android adds one, this list shrinks.
    const webOnly = features.filter((f) => !android.has(f.label)).map((f) => f.label);
    expect(webOnly).toEqual(['Map', 'Safety', 'Day profiles', 'Family Display', 'This server', 'Notifications', 'AI and API access']);
  });
});
