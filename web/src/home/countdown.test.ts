import { describe, expect, it } from 'vitest';
import { countdownRows, countdownText, daysUntil, tripRows, withTrips } from './countdown';

const now = new Date(2026, 11, 22, 18, 0);
const occ = (eventId: string, start: Date, end: Date, group = 'g') => ({ group, eventId, occurrenceKey: start.toISOString(), start: start.toISOString(), end: end.toISOString() }) as never;

describe('countdown', () => {
  it('counts calendar days, not 24-hour spans', () => {
    expect(daysUntil(new Date(2026, 11, 22, 23, 0).toISOString(), now)).toBe(0);
    expect(daysUntil(new Date(2026, 11, 23, 0, 30).toISOString(), now)).toBe(1);
    expect(daysUntil(new Date(2026, 11, 25, 11, 0).toISOString(), now)).toBe(3);
  });
  it('words for days and for sleeps', () => {
    expect(countdownText(0, 'days')).toBe('Today');
    expect(countdownText(1, 'days')).toBe('Tomorrow');
    expect(countdownText(5, 'days')).toBe('5 days');
    expect(countdownText(0, 'sleeps')).toBe('Today');
    expect(countdownText(1, 'sleeps')).toBe('1 sleep');
    expect(countdownText(5, 'sleeps')).toBe('5 sleeps');
  });
  it('shows the next occurrence of each event once, skipping finished ones', () => {
    const rows = countdownRows(
      [
        occ('past', new Date(2026, 11, 20, 9), new Date(2026, 11, 20, 10)),
        occ('soccer', new Date(2026, 11, 30, 16), new Date(2026, 11, 30, 17)),
        occ('soccer', new Date(2026, 11, 23, 16), new Date(2026, 11, 23, 17)),
        occ('picnic', new Date(2026, 11, 25, 11), new Date(2026, 11, 25, 13)),
      ],
      now,
      5,
    );
    expect(rows.map((r) => r.eventId)).toEqual(['soccer', 'picnic']);
    expect(countdownRows([occ('a', new Date(2026, 11, 23, 9), new Date(2026, 11, 23, 10))], now, 0)).toEqual([]);
  });
});

describe('trips in the countdown', () => {
  const now = new Date(2027, 2, 1, 9, 0);
  const trips = [
    { id: 't1', name: 'Coast', start: '2027-03-08', end: '2027-03-10' },
    { id: 't2', name: 'Done', start: '2027-02-01', end: '2027-02-03' },
    { id: 't3', name: 'Away now', start: '2027-02-27', end: '2027-03-02' },
    { id: 't4', name: 'Kept', start: '2027-04-01', end: '2027-04-02', archived: true },
    { id: 't5', name: 'No dates' },
  ];
  it('lists only trips with dates that have not ended and are not archived', () => {
    expect(tripRows(trips, 'Cedar', now).map((r) => r.title)).toEqual(['Coast', 'Away now']);
  });
  it('counts to the first day', () => {
    const r = tripRows(trips, 'Cedar', now)[0];
    expect(daysUntil(r.start, now)).toBe(7);
  });
  it('leaves out a trip already on the calendar with its name on its first day', () => {
    const t = tripRows(trips, 'Cedar', now);
    const ev = [{ ...t[0], eventId: 'e1', title: 'Coast', group: 'Cedar' }];
    expect(withTrips(ev, t).map((r) => r.title)).toEqual(['Coast', 'Away now']);
    expect(withTrips([], t).length).toBe(2);
  });
});
