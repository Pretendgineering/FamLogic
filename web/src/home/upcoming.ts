// What the Upcoming events tile shows, kept apart so it can be tested.
import type { CalendarOccurrence } from '../api/client';

export type Upcoming = CalendarOccurrence & { group: string };

/** Occurrences that have not finished yet, soonest first, at most `limit`. */
export function nextUp(list: Upcoming[], now: Date, limit: number): Upcoming[] {
  return list
    .filter((o) => new Date(o.end).getTime() > now.getTime())
    .sort((a, b) => (a.start < b.start ? -1 : a.start > b.start ? 1 : 0))
    .slice(0, limit);
}

/** How many events a tile of this size shows. */
export const rowsFor = (w: number, h: number) => (h < 2 ? 1 : w >= 4 ? 5 : 3);

/** "Today", "Tomorrow" or the weekday and date, then the time unless it is an all-day event. */
export function whenText(o: { start: string; allDay: boolean }, now: Date): string {
  const d = new Date(o.start);
  const day0 = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((day0(d) - day0(now)) / 86400000);
  const day = diff <= 0 ? 'Today' : diff === 1 ? 'Tomorrow' : d.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' });
  if (o.allDay) return day;
  return `${day}, ${d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}`;
}
