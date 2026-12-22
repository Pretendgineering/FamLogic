import { describe, expect, it } from 'vitest';
import { barParts, daysWords, hhmm, minutes, spanWords } from './words';

describe('timeline words', () => {
  it('reads and writes times', () => {
    expect(hhmm(450)).toBe('07:30');
    expect(minutes('07:30')).toBe(450);
    expect(minutes('25:00')).toBe(-1);
    expect(minutes('nope')).toBe(-1);
  });
  it('names the common day sets', () => {
    expect(daysWords([4, 3, 2, 1, 0])).toBe('Weekdays');
    expect(daysWords([6, 5])).toBe('Weekends');
    expect(daysWords([0, 2])).toBe('Mon, Wed');
    expect(daysWords([])).toBe('No days');
  });
  it('says when a block runs overnight and splits it on the bar', () => {
    expect(spanWords(1320, 360)).toBe('22:00 to 06:00 (next morning)');
    expect(barParts(1320, 360)).toHaveLength(2);
    expect(barParts(420, 480)).toHaveLength(1);
  });
});
