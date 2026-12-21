import { describe, expect, it } from 'vitest';
import { applyPrefs, readPrefs, savePrefs, themeIds } from './mode';

const mem = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};
const start = { mode: 'standard', theme: 'dracula', scheme: 'system' };

describe('ui preferences', () => {
  it('start as Standard, the default theme and the device scheme', () => {
    expect(readPrefs(mem())).toEqual(start);
  });
  it('round-trip', () => {
    const s = mem();
    savePrefs(s, { mode: 'easy', theme: 'hannah', scheme: 'dark' });
    expect(readPrefs(s)).toEqual({ mode: 'easy', theme: 'hannah', scheme: 'dark' });
  });
  it('ignore damaged or unknown values', () => {
    const s = mem();
    s.setItem('famlogic.ui', '{"mode":"huge","theme":"neon","scheme":"dim"}');
    expect(readPrefs(s)).toEqual(start);
    s.setItem('famlogic.ui', 'not json');
    expect(readPrefs(s)).toEqual(start);
  });
  it('keep twelve themes with the designated last one last', () => {
    expect(themeIds).toHaveLength(12);
    expect(themeIds[themeIds.length - 1]).toBe('hannah');
  });
  it('apply to the root element, following the device when the scheme is system', () => {
    const root = { dataset: {} as Record<string, string | undefined> };
    applyPrefs(root, { mode: 'easy', theme: 'ocean', scheme: 'system' }, true);
    expect(root.dataset).toEqual({ mode: 'easy', theme: 'ocean', scheme: 'dark' });
    applyPrefs(root, { mode: 'easy', theme: 'ocean', scheme: 'light' }, true);
    expect(root.dataset.scheme).toBe('light');
  });
});
