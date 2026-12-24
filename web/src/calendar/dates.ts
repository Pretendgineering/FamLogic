// Date arithmetic for the calendar screens. Days are plain "YYYY-MM-DD" keys
// worked out as calendar dates, never as 24-hour steps, so a daylight-saving
// change cannot shift a day. Timed events are placed by the viewer's own clock;
// all-day events by the date in the event's own zone.
import type { CalendarOccurrence } from '../api/client';

export type View = 'month' | 'week' | 'workweek' | 'threeday' | 'day' | 'agenda';

const pad = (n: number) => String(n).padStart(2, '0');
export const keyOf = (y: number, m: number, d: number) => `${y}-${pad(m)}-${pad(d)}`;
export function parseKey(k: string): { y: number; m: number; d: number } {
  const [y, m, d] = k.split('-').map(Number);
  return { y, m, d };
}
const utcDate = (k: string) => {
  const { y, m, d } = parseKey(k);
  return new Date(Date.UTC(y, m - 1, d));
};
const fromUtc = (t: Date) => keyOf(t.getUTCFullYear(), t.getUTCMonth() + 1, t.getUTCDate());

export function addDays(k: string, n: number): string {
  const t = utcDate(k);
  t.setUTCDate(t.getUTCDate() + n);
  return fromUtc(t);
}
export function addMonths(k: string, n: number): string {
  const { y, m, d } = parseKey(k);
  const first = new Date(Date.UTC(y, m - 1 + n, 1));
  const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
  return keyOf(first.getUTCFullYear(), first.getUTCMonth() + 1, Math.min(d, last));
}
export function weekday(k: string): number {
  return utcDate(k).getUTCDay(); // 0 is Sunday
}
export function daysBetween(a: string, b: string): number {
  return Math.round((utcDate(b).getTime() - utcDate(a).getTime()) / 86400000);
}
/** The first day of the week containing k. firstDay is 0 for Sunday, 1 for Monday. */
export function weekStart(k: string, firstDay: number): string {
  return addDays(k, -((weekday(k) - firstDay + 7) % 7));
}
export function todayKey(now = new Date()): string {
  return keyOf(now.getFullYear(), now.getMonth() + 1, now.getDate());
}

/** The viewer's first day of the week: 0 Sunday, 1 Monday. Monday when the browser does not say. */
export function localFirstDay(): number {
  try {
    const wi = (new Intl.Locale(navigator.language) as unknown as { weekInfo?: { firstDay: number } }).weekInfo;
    if (wi) return wi.firstDay % 7;
  } catch {
    /* an older browser */
  }
  return 1;
}

export interface Cell {
  key: string;
  inMonth: boolean;
}
/** Six weeks covering the month of k, so the grid keeps one height. */
export function monthGrid(k: string, firstDay: number): Cell[] {
  const { y, m } = parseKey(k);
  const first = keyOf(y, m, 1);
  const start = weekStart(first, firstDay);
  return Array.from({ length: 42 }, (_, i) => {
    const key = addDays(start, i);
    return { key, inMonth: parseKey(key).m === m };
  });
}
export function weekDays(k: string, firstDay: number): string[] {
  const s = weekStart(k, firstDay);
  return Array.from({ length: 7 }, (_, i) => addDays(s, i));
}

/** Monday to Friday of the week containing k. */
export function workWeekDays(k: string): string[] {
  const s = weekStart(k, 1);
  return Array.from({ length: 5 }, (_, i) => addDays(s, i));
}
/** The days a list view shows, when it is not the month or the agenda. */
export function listDays(view: View, k: string, firstDay: number): string[] {
  switch (view) {
    case 'week':
      return weekDays(k, firstDay);
    case 'workweek':
      return workWeekDays(k);
    case 'threeday':
      return [k, addDays(k, 1), addDays(k, 2)];
    case 'day':
      return [k];
    default:
      return Array.from({ length: 31 }, (_, i) => addDays(k, i));
  }
}

/** The days a view shows, as first day and the day after the last. */
export function range(view: View, k: string, firstDay: number): { first: string; after: string } {
  switch (view) {
    case 'month': {
      const g = monthGrid(k, firstDay);
      return { first: g[0].key, after: addDays(g[41].key, 1) };
    }
    case 'week': {
      const d = weekDays(k, firstDay);
      return { first: d[0], after: addDays(d[6], 1) };
    }
    case 'workweek': {
      const d = workWeekDays(k);
      return { first: d[0], after: addDays(d[4], 1) };
    }
    case 'threeday':
      return { first: k, after: addDays(k, 3) };
    case 'day':
      return { first: k, after: addDays(k, 1) };
    default:
      return { first: k, after: addDays(k, 31) };
  }
}
/** Local midnight at the start of a day key, as an ISO instant. */
export function localMidnight(k: string): string {
  const { y, m, d } = parseKey(k);
  return new Date(y, m - 1, d).toISOString();
}
export function moveAnchor(view: View, k: string, dir: 1 | -1): string {
  switch (view) {
    case 'month':
      return addMonths(k, dir);
    case 'week':
    case 'workweek':
      return addDays(k, 7 * dir);
    case 'threeday':
      return addDays(k, 3 * dir);
    case 'day':
      return addDays(k, dir);
    default:
      return addDays(k, 31 * dir);
  }
}

function dateIn(zone: string, t: Date): string {
  const p = new Intl.DateTimeFormat('en-CA', { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(t);
  return p; // en-CA is YYYY-MM-DD
}

/** The day keys an occurrence covers. */
export function daysOf(o: Pick<CalendarOccurrence, 'start' | 'end' | 'allDay' | 'zone'>): string[] {
  const s = new Date(o.start);
  const e = new Date(o.end);
  if (o.allDay) {
    const first = dateIn(o.zone, s);
    const n = Math.max(1, daysBetween(first, dateIn(o.zone, e)));
    return Array.from({ length: n }, (_, i) => addDays(first, i));
  }
  const first = todayKey(s);
  // An event that ends exactly at midnight does not spill into the next day.
  const lastMoment = e.getTime() > s.getTime() ? new Date(e.getTime() - 1) : e;
  const n = daysBetween(first, todayKey(lastMoment)) + 1;
  return Array.from({ length: Math.max(1, n) }, (_, i) => addDays(first, i));
}

/** Occurrences grouped by the day they show on, all-day first then by start. */
export function byDay(list: CalendarOccurrence[]): Map<string, CalendarOccurrence[]> {
  const out = new Map<string, CalendarOccurrence[]>();
  for (const o of list) for (const d of daysOf(o)) (out.get(d) ?? out.set(d, []).get(d)!).push(o);
  for (const l of out.values())
    l.sort((a, b) => Number(b.allDay) - Number(a.allDay) || a.start.localeCompare(b.start) || a.eventId.localeCompare(b.eventId));
  return out;
}

export function timeLabel(iso: string): string {
  return new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}
export function dayLabel(k: string, opts: Intl.DateTimeFormatOptions = { weekday: 'long', day: 'numeric', month: 'long' }): string {
  return new Intl.DateTimeFormat([], { ...opts, timeZone: 'UTC' }).format(utcDate(k));
}
export function monthLabel(k: string): string {
  return new Intl.DateTimeFormat([], { month: 'long', year: 'numeric', timeZone: 'UTC' }).format(utcDate(k));
}
/** The viewer's own zone, for new events. */
export function localZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
}
