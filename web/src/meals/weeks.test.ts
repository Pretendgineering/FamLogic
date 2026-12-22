import { describe, expect, it } from 'vitest';
import { iso, nudge, weekDays, weekStart } from './weeks';

describe('meal weeks', () => {
  it('starts the week on Monday', () => {
    expect(iso(weekStart(new Date(2026, 11, 22)))).toBe('2026-12-21');
    expect(iso(weekStart(new Date(2026, 11, 27)))).toBe('2026-12-21');
    expect(iso(weekStart(new Date(2026, 11, 21)))).toBe('2026-12-21');
  });
  it('lists seven days across a month end', () => {
    const d = weekDays(new Date(2026, 11, 28));
    expect(d[0]).toBe('2026-12-28');
    expect(d[6]).toBe('2027-01-03');
  });
  it('nudges a meal with the arrow keys and stops at the edges', () => {
    const days = weekDays(new Date(2026, 11, 21));
    const slots = ['Breakfast', 'Lunch', 'Dinner'];
    expect(nudge(days, slots, '2026-12-22', 'Dinner', 'ArrowRight')).toEqual({ day: '2026-12-23', slot: 'Dinner' });
    expect(nudge(days, slots, '2026-12-22', 'Dinner', 'ArrowUp')).toEqual({ day: '2026-12-22', slot: 'Lunch' });
    expect(nudge(days, slots, '2026-12-21', 'Dinner', 'ArrowLeft')).toBeNull();
    expect(nudge(days, slots, '2026-12-22', 'Dinner', 'ArrowDown')).toBeNull();
  });
});
