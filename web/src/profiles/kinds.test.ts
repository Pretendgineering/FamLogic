import { describe, expect, it } from 'vitest';
import { ageOn, birthdayText, kinds, missingKinds, sectionTitle, shownName, updatedAgo } from './kinds';

describe('section kinds', () => {
  it('are in the order the spec lists them, with custom last', () => {
    expect(kinds.map((k) => k.id)).toEqual(['contact', 'family', 'health', 'school', 'likes', 'routines', 'sizes', 'gifts', 'identity', 'feeding', 'vet', 'custom']);
  });
  it('offers only the kinds a card lacks, and custom always', () => {
    expect(missingKinds(['contact', 'health', 'custom']).map((k) => k.id)).toEqual(['family', 'school', 'likes', 'routines', 'sizes', 'gifts', 'custom']);
    expect(missingKinds(['identity'], true).map((k) => k.id)).toEqual(['contact', 'health', 'likes', 'routines', 'feeding', 'vet', 'custom']);
  });
  it('titles a custom section by its own title', () => {
    expect(sectionTitle({ kind: 'custom', title: 'Swim club' })).toBe('Swim club');
    expect(sectionTitle({ kind: 'custom', title: '' })).toBe('Other');
    expect(sectionTitle({ kind: 'sizes', title: '' })).toBe('Sizes');
  });
  it('says gift ideas are hidden from the person they are about', () => {
    expect(kinds.find((k) => k.id === 'gifts')?.who).toMatch(/except the person/);
  });
});

describe('names and dates', () => {
  it('prefers the preferred name', () => {
    expect(shownName({ name: 'Margaret', preferredName: 'Mags' })).toBe('Mags');
    expect(shownName({ name: 'Pip', preferredName: '' })).toBe('Pip');
  });
  it('counts whole years', () => {
    expect(ageOn('2016-04-09', new Date(2026, 3, 8))).toBe(9);
    expect(ageOn('2016-04-09', new Date(2026, 3, 9))).toBe(10);
    expect(ageOn('--04-09', new Date(2026, 3, 9))).toBeNull();
    expect(ageOn('', new Date())).toBeNull();
  });
  it('writes a birthday with or without the year', () => {
    expect(birthdayText('2016-04-09')).toBe('9 April 2016');
    expect(birthdayText('--04-09')).toBe('9 April');
    expect(birthdayText('2016-04-09', false)).toBe('9 April');
    expect(birthdayText('')).toBe('');
  });
  it('says how long ago a detail changed', () => {
    const now = new Date('2026-12-22T12:00:00Z');
    expect(updatedAgo('2026-12-22T01:00:00Z', now)).toBe('today');
    expect(updatedAgo('2026-12-21T01:00:00Z', now)).toBe('yesterday');
    expect(updatedAgo('2026-12-15T12:00:00Z', now)).toBe('7 days ago');
    expect(updatedAgo('2026-11-01T12:00:00Z', now)).toBe('7 weeks ago');
    expect(updatedAgo('2026-03-22T12:00:00Z', now)).toBe('9 months ago');
    expect(updatedAgo('nonsense', now)).toBe('');
  });
});
