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
