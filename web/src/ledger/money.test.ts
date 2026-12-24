import { describe, expect, it } from 'vitest';
import { editableMinor, formatMinor, MAX_MINOR, parseMinor } from './money';

describe('parseMinor', () => {
  it('reads whole and decimal amounts exactly', () => {
    expect(parseMinor('12', 2)).toBe(1200);
    expect(parseMinor('12.5', 2)).toBe(1250);
    expect(parseMinor('12,50', 2)).toBe(1250);
    expect(parseMinor('0.07', 2)).toBe(7);
    expect(parseMinor('-3.07', 2)).toBe(-307);
    expect(parseMinor('+4', 2)).toBe(400);
    expect(parseMinor('1500', 0)).toBe(1500);
    expect(parseMinor('1.234', 3)).toBe(1234);
    expect(parseMinor('19.99', 2)).toBe(1999); // 19.99 * 100 is 1998.9999999999998 as a float
    expect(parseMinor('1.15', 2)).toBe(115);
  });
  it('refuses what it cannot keep exactly', () => {
    for (const t of ['', ' ', 'abc', '1.234', '1,234.50', '1.2.3', '12 USD', '--1', '.5']) expect(parseMinor(t, 2)).toBeNull();
    expect(parseMinor('1.5', 0)).toBeNull();
    expect(parseMinor('99999999999999999', 2)).toBeNull();
    expect(parseMinor(String(MAX_MINOR / 100 + 1), 2)).toBeNull();
    expect(parseMinor(String(MAX_MINOR / 100), 2)).toBe(MAX_MINOR);
  });
});

describe('formatMinor and editableMinor', () => {
  it('keep every digit and the sign', () => {
    expect(formatMinor(7, 'USD', 2)).toMatch(/^0[.,]07 USD$/);
    expect(formatMinor(-123456, 'USD', 2)).toMatch(/^\u22121.234[.,]56 USD$|^\u22121\u202f234[.,]56 USD$|^\u22121\u00a0234[.,]56 USD$|^\u22121 234[.,]56 USD$/);
    expect(formatMinor(1500, 'JPY', 0)).toMatch(/^1.500 JPY$|^1,500 JPY$|^1\u00a0500 JPY$|^1\u202f500 JPY$|^1500 JPY$/);
  });
  it('turns minor units back into what a person edits', () => {
    expect(editableMinor(1250, 2)).toBe('12.50');
    expect(editableMinor(-7, 2)).toBe('-0.07');
    expect(editableMinor(1500, 0)).toBe('1500');
    for (const n of [0, 1, 99, 100, -1999, 123456789]) expect(parseMinor(editableMinor(n, 2), 2)).toBe(n);
  });
});
