import { describe, expect, it } from 'vitest';
import { addDays, addMonths, byDay, daysOf, listDays, monthGrid, moveAnchor, range, weekDays, weekStart, workWeekDays } from './dates';

describe('calendar dates', () => {
  it('adds days and months as calendar dates', () => {
    expect(addDays('2026-03-08', 1)).toBe('2026-03-09'); // the day clocks go forward
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
    expect(addMonths('2026-01-31', 1)).toBe('2026-02-28');
    expect(addMonths('2028-01-31', 1)).toBe('2028-02-29');
    expect(addMonths('2026-01-15', -2)).toBe('2025-11-15');
  });
  it('finds the start of the week for either first day', () => {
    expect(weekStart('2026-12-23', 1)).toBe('2026-12-21'); // a Wednesday; Monday start
    expect(weekStart('2026-12-23', 0)).toBe('2026-12-20');
    expect(weekDays('2026-12-23', 1)).toHaveLength(7);
    expect(weekStart('2026-12-21', 1)).toBe('2026-12-21');
  });
  it('lays a month out as six whole weeks', () => {
    const g = monthGrid('2026-12-15', 1);
    expect(g).toHaveLength(42);
    expect(g[0].key).toBe('2026-11-30');
    expect(g.filter((c) => c.inMonth)).toHaveLength(31);
    expect(range('month', '2026-12-15', 1)).toEqual({ first: '2026-11-30', after: '2027-01-11' });
  });
  it('places an all-day event by its own zone and spans its days', () => {
    // 24 to 27 December in Auckland (UTC+13): the instants are the evening before in UTC.
    const o = { start: '2026-12-23T11:00:00Z', end: '2026-12-27T11:00:00Z', allDay: true, zone: 'Pacific/Auckland' };
    expect(daysOf(o)).toEqual(['2026-12-24', '2026-12-25', '2026-12-26', '2026-12-27']);
    expect(daysOf({ start: '2026-12-24T00:00:00Z', end: '2026-12-25T00:00:00Z', allDay: true, zone: 'UTC' })).toEqual(['2026-12-24']);
  });
  it('sorts a day with all-day events first', () => {
    const base = { calendarId: 'c', occurrenceKey: 'k', title: 't', notes: '', location: '', zone: 'UTC', recurring: false, moved: false };
    const m = byDay([
      { ...base, eventId: 'b', start: '2026-12-24T09:00:00Z', end: '2026-12-24T10:00:00Z', allDay: false },
      { ...base, eventId: 'a', start: '2026-12-24T00:00:00Z', end: '2026-12-25T00:00:00Z', allDay: true },
      { ...base, eventId: 'c', start: '2026-12-24T08:00:00Z', end: '2026-12-24T08:30:00Z', allDay: false },
    ]);
    expect(m.get('2026-12-24')!.map((o) => o.eventId)).toEqual(['a', 'c', 'b']);
  });

  it('shows the work week as Monday to Friday whichever day the week starts on', () => {
    expect(workWeekDays('2026-12-23')).toEqual(['2026-12-21', '2026-12-22', '2026-12-23', '2026-12-24', '2026-12-25']);
    expect(workWeekDays('2026-12-27')).toEqual(['2026-12-21', '2026-12-22', '2026-12-23', '2026-12-24', '2026-12-25']); // a Sunday
    expect(range('workweek', '2026-12-23', 0)).toEqual({ first: '2026-12-21', after: '2026-12-26' });
    expect(moveAnchor('workweek', '2026-12-23', 1)).toBe('2026-12-30');
  });

  it('shows three days from the one in front of you and moves three at a time', () => {
    expect(listDays('threeday', '2026-12-30', 1)).toEqual(['2026-12-30', '2026-12-31', '2027-01-01']);
    expect(range('threeday', '2026-12-30', 1)).toEqual({ first: '2026-12-30', after: '2027-01-02' });
    expect(moveAnchor('threeday', '2026-12-30', 1)).toBe('2027-01-02');
    expect(moveAnchor('threeday', '2026-12-30', -1)).toBe('2026-12-27');
  });
});
