import { describe, expect, it } from 'vitest';
import { mondayOf, shareLine, shiftWeek, valueText } from './fairness';

describe('fairness words', () => {
  it('words values by measure', () => {
    expect(valueText('count', 1)).toBe('1 chore');
    expect(valueText('minutes', 30)).toBe('30 minutes');
    expect(valueText('stars', 2)).toBe('2 stars');
    expect(valueText('weight', 4)).toBe('4 effort');
  });
  it('says what was done, missed and excused', () => {
    expect(shareLine({ memberId: 'm', assigned: 4, completed: 3, missed: 1, value: 3, excusedDays: 2, availableDays: 5 })).toBe('3 of 4 done, 1 missed, 2 days away');
    expect(shareLine({ memberId: 'm', assigned: 2, completed: 2, missed: 0, value: 2, excusedDays: 0, availableDays: 7 })).toBe('2 of 2 done');
  });
  it('finds and moves the Monday', () => {
    expect(mondayOf(new Date('2026-12-22T12:00:00Z'))).toBe('2026-12-21');
    expect(mondayOf(new Date('2026-12-27T23:00:00Z'))).toBe('2026-12-21');
    expect(shiftWeek('2026-12-21', -1)).toBe('2026-12-14');
    expect(shiftWeek('2026-12-28', 1)).toBe('2027-01-04');
  });
});
