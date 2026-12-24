import { describe, expect, it } from 'vitest';
import { PICTURES, pictureName, pinWords } from './pictures';

describe('picture PINs', () => {
  it('has eight pictures standing for the digits 1 to 8, each with its own plain name', () => {
    expect(PICTURES.map((p) => p.digit)).toEqual(['1', '2', '3', '4', '5', '6', '7', '8']);
    expect(new Set(PICTURES.map((p) => p.name)).size).toBe(8);
    for (const p of PICTURES) expect(p.shapes.length).toBeGreaterThan(0);
  });
  it('reads a picture PIN out in words and never leaks digits', () => {
    expect(pictureName('3')).toBe('Star');
    expect(pinWords('134')).toBe('Sun, Star, Heart');
    expect(pinWords('0')).toBe('');
  });
});
