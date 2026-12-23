import { describe, expect, it } from 'vitest';
import { frigateNote, kindLabel, kindsToShow, toggleKind } from './plan';

describe('camera alert choices', () => {
  it('shows the usual kinds, then any other already picked', () => {
    expect(kindsToShow(['person']).slice(0, 2)).toEqual(['person', 'car']);
    expect(kindsToShow(['person', 'raccoon']).at(-1)).toBe('raccoon');
    expect(kindsToShow(['person']).filter((k) => k === 'person')).toHaveLength(1);
  });
  it('ticks and clears a kind without repeats', () => {
    expect(toggleKind(['person'], 'car', true)).toEqual(['person', 'car']);
    expect(toggleKind(['person', 'car'], 'person', false)).toEqual(['car']);
    expect(toggleKind(['person'], 'person', true)).toEqual(['person']);
  });
  it('reads a kind as words', () => {
    expect(kindLabel('license_plate')).toBe('License plate');
  });
  it('says something only when Frigate is down', () => {
    expect(frigateNote('ok')).toBe('');
    expect(frigateNote(undefined)).toBe('');
    expect(frigateNote('offline')).toMatch(/could not be reached/);
  });
});
