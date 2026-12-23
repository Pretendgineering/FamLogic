import { describe, expect, it } from 'vitest';
import { monthDay, today, yearsAgo } from './memories';

describe('Memories helpers', () => {
  it('writes the person\'s own today as year-month-day', () => {
    expect(today(new Date(2026, 11, 3))).toBe('2026-12-03');
  });
  it('says how many years ago a post was', () => {
    expect(yearsAgo('2025-12-23T10:00:00Z', '2026-12-23')).toBe('1 year ago');
    expect(yearsAgo('2023-12-23T10:00:00Z', '2026-12-23')).toBe('3 years ago');
  });
  it('writes a hidden day as month-day', () => {
    expect(monthDay('2026-12-23')).toBe('12-23');
  });
});
