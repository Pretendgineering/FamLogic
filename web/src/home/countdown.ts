// What the Countdown tile shows (06P, IDEA-026), kept apart so it can be tested.
// A countdown is days (or sleeps) to a calendar event; it never starts a timer.
import type { Upcoming } from './upcoming';

/** Whole calendar days from today to the day of `start` (0 is today). */
export function daysUntil(start: string, now: Date): number {
  const day0 = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  return Math.round((day0(new Date(start)) - day0(now)) / 86400000);
}

/** "Today", "Tomorrow", "5 days" or, in the child-friendly view, "1 sleep" or "5 sleeps". */
export function countdownText(days: number, unit: 'days' | 'sleeps'): string {
  if (days <= 0) return 'Today';
  if (unit === 'sleeps') return days === 1 ? '1 sleep' : `${days} sleeps`;
  return days === 1 ? 'Tomorrow' : `${days} days`;
}

/** The next occurrence of each event that has not finished, soonest first, at most `limit`. */
export function countdownRows(list: Upcoming[], now: Date, limit: number): Upcoming[] {
  const seen = new Set<string>();
  return list
    .filter((o) => new Date(o.end).getTime() > now.getTime())
    .sort((a, b) => (a.start < b.start ? -1 : a.start > b.start ? 1 : 0))
    .filter((o) => {
      const k = o.group + o.eventId;
      if (seen.has(k)) return false;
      seen.add(k);
      return true;
    })
    .slice(0, limit);
}

/** The trips a person can read that have not started or ended yet, as countdown rows. */
export function tripRows(trips: { id: string; name: string; start?: string; end?: string; archived?: boolean }[], group: string, now: Date): Upcoming[] {
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
  return trips
    .filter((t) => !t.archived && t.start && (t.end || t.start) >= today)
    .map((t): Upcoming => ({ eventId: `trip:${t.id}`, title: t.name, start: `${t.start}T00:00:00`, end: `${t.end || t.start}T23:59:59`, allDay: true, group, calendarId: '', occurrenceKey: `trip:${t.id}`, notes: '', location: '', zone: '', recurring: false, moved: false }));
}

/** Calendar rows with trip rows added, leaving out a trip that is already on the calendar as an event with its name on its first day. */
export function withTrips(events: Upcoming[], trips: Upcoming[]): Upcoming[] {
  const day = (s: string) => s.slice(0, 10);
  const have = new Set(events.map((e) => `${e.group}|${e.title}|${day(e.start)}`));
  return [...events, ...trips.filter((t) => !have.has(`${t.group}|${t.title}|${day(t.start)}`))];
}
