import { describe, expect, it } from 'vitest';
import { amount, line, parseQuantity, stepsFrom } from './words';

describe('recipe words', () => {
  it('writes numbers without trailing zeros', () => {
    expect(amount(1.5)).toBe('1.5');
    expect(amount(200)).toBe('200');
    expect(amount(0.3333)).toBe('0.33');
  });
  it('reads a line with its unit, and to-taste lines without a number', () => {
    expect(line({ name: 'Pasta', quantity: 200, unit: 'g' })).toBe('200 g Pasta');
    expect(line({ name: 'Salt', toTaste: true })).toBe('Salt, to taste');
  });
  it('parses the quantity box', () => {
    expect(parseQuantity('')).toBeUndefined();
    expect(parseQuantity('1,5')).toBe(1.5);
    expect(parseQuantity('lots')).toBe(-1);
  });
  it('splits steps by line', () => {
    expect(stepsFrom('Boil\n\n  Drain  \n')).toEqual(['Boil', 'Drain']);
  });
});
