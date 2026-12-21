import { describe, expect, it } from 'vitest';
import { applyPrefs, readPrefs, savePrefs } from './mode';

const mem = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};

describe('ui preferences', () => {
  it('start as Standard and light', () => {
    expect(readPrefs(mem())).toEqual({ mode: 'standard', theme: 'light' });
  });
  it('round-trip', () => {
    const s = mem();
    savePrefs(s, { mode: 'easy', theme: 'harbor' });
    expect(readPrefs(s)).toEqual({ mode: 'easy', theme: 'harbor' });
  });
  it('ignore damaged or unknown values', () => {
    const s = mem();
    s.setItem('famlogic.ui', '{"mode":"huge","theme":"neon"}');
    expect(readPrefs(s)).toEqual({ mode: 'standard', theme: 'light' });
    s.setItem('famlogic.ui', 'not json');
    expect(readPrefs(s)).toEqual({ mode: 'standard', theme: 'light' });
  });
  it('apply to the root element', () => {
    const root = { dataset: {} as Record<string, string | undefined> };
    applyPrefs(root, { mode: 'easy', theme: 'dark' });
    expect(root.dataset).toEqual({ mode: 'easy', theme: 'dark' });
  });
});
