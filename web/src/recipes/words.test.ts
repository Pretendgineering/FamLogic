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

import { durationsIn, spokenDuration } from './words';

describe('Cooking mode words', () => {
  it('finds the durations a step mentions', () => {
    expect(durationsIn('Simmer for 10 minutes, then rest 1 hour.')).toEqual([600, 3600]);
    expect(durationsIn('Stir 30 sec and add 2 cups of rice')).toEqual([30]);
    expect(durationsIn('Bake at 180 degrees')).toEqual([]);
  });
  it('says a duration out loud', () => {
    expect(spokenDuration(600)).toBe('10 minutes');
    expect(spokenDuration(5400)).toBe('1 hour 30 minutes');
    expect(spokenDuration(45)).toBe('45 seconds');
  });
});
