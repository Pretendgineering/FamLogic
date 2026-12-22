import { describe, expect, it } from 'vitest';
import { nextUp, rowsFor, whenText, type Upcoming } from './upcoming';

const occ = (title: string, start: string, end: string, allDay = false): Upcoming => ({ eventId: title, calendarId: 'c', occurrenceKey: title, title, notes: '', location: '', zone: 'UTC', start, end, allDay, recurring: false, moved: false, group: 'Cedar' });
const now = new Date('2026-12-22T10:00:00');

describe('upcoming events tile', () => {
  it('drops finished events, sorts soonest first and limits the rows', () => {
    const list = [occ('late', '2026-12-24T09:00:00', '2026-12-24T10:00:00'), occ('done', '2026-12-22T08:00:00', '2026-12-22T09:00:00'), occ('now', '2026-12-22T09:30:00', '2026-12-22T11:00:00'), occ('soon', '2026-12-23T09:00:00', '2026-12-23T10:00:00')];
    expect(nextUp(list, now, 2).map((o) => o.title)).toEqual(['now', 'soon']);
  });
  it('shows more rows on bigger tiles', () => {
    expect([rowsFor(2, 1), rowsFor(2, 2), rowsFor(4, 2)]).toEqual([1, 3, 5]);
  });
  it('says today, tomorrow or the day, with the time unless all day', () => {
    expect(whenText({ start: '2026-12-22T15:30:00', allDay: false }, now)).toMatch(/^Today, /);
    expect(whenText({ start: '2026-12-23T08:00:00', allDay: true }, now)).toBe('Tomorrow');
    expect(whenText({ start: '2026-12-30T08:00:00', allDay: true }, now)).toMatch(/30/);
  });
});
