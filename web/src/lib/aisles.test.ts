import { describe, expect, it } from 'vitest';
import { moveAisle, newAisle, nudgeAisle } from './aisles';

describe('aisle order helpers', () => {
  const l = ['Produce', 'Dairy', 'Bakery', 'Frozen'];
  it('moves an aisle before another, down or up', () => {
    expect(moveAisle(l, 0, 2)).toEqual(['Dairy', 'Produce', 'Bakery', 'Frozen']);
    expect(moveAisle(l, 3, 1)).toEqual(['Produce', 'Frozen', 'Dairy', 'Bakery']);
    expect(moveAisle(l, 1, -1)).toEqual(['Produce', 'Bakery', 'Frozen', 'Dairy']);
  });
  it('leaves the list alone when nothing moves', () => {
    expect(moveAisle(l, 2, 2)).toBe(l);
    expect(moveAisle(l, 9, 0)).toBe(l);
  });
  it('nudges one place, and does nothing at either end', () => {
    expect(nudgeAisle(l, 1, 'up')).toEqual(['Dairy', 'Produce', 'Bakery', 'Frozen']);
    expect(nudgeAisle(l, 1, 'down')).toEqual(['Produce', 'Bakery', 'Dairy', 'Frozen']);
    expect(nudgeAisle(l, 0, 'up')).toBeNull();
    expect(nudgeAisle(l, 3, 'down')).toBeNull();
  });
  it('refuses a blank, a repeated or a reserved name', () => {
    expect(newAisle(l, '  Deli   counter ')).toBe('Deli counter');
    expect(newAisle(l, 'dairy')).toBe('');
    expect(newAisle(l, ' ')).toBe('');
    expect(newAisle(l, 'Other')).toBe('');
  });
});
