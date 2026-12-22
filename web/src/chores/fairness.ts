// Plain words for the weekly fairness view. No ranking, no scores: just what each
// person did, what was missed, and days away that are not held against them.
import type { ChoreShare, FairnessMeasure } from '../api/client';

export const measureLabels: Record<FairnessMeasure, string> = {
  count: 'Number of chores',
  minutes: 'Time spent',
  weight: 'Effort',
  stars: 'Stars earned',
};

export function valueText(measure: FairnessMeasure, v: number): string {
  switch (measure) {
    case 'minutes':
      return `${v} ${v === 1 ? 'minute' : 'minutes'}`;
    case 'stars':
      return `${v} ${v === 1 ? 'star' : 'stars'}`;
    case 'weight':
      return `${v} effort`;
    default:
      return `${v} ${v === 1 ? 'chore' : 'chores'}`;
  }
}

export function shareLine(s: ChoreShare): string {
  const parts = [`${s.completed} of ${s.assigned} done`];
  if (s.missed) parts.push(`${s.missed} missed`);
  if (s.excusedDays) parts.push(`${s.excusedDays} ${s.excusedDays === 1 ? 'day' : 'days'} away`);
  return parts.join(', ');
}

/** Monday of the week containing the date, in UTC, as YYYY-MM-DD. */
export function mondayOf(d: Date): string {
  const x = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()));
  x.setUTCDate(x.getUTCDate() - ((x.getUTCDay() + 6) % 7));
  return x.toISOString().slice(0, 10);
}

export function shiftWeek(monday: string, weeks: number): string {
  const x = new Date(monday + 'T00:00:00Z');
  x.setUTCDate(x.getUTCDate() + weeks * 7);
  return x.toISOString().slice(0, 10);
}

export function weekTitle(from: string): string {
  return 'Week of ' + new Date(from + 'T00:00:00Z').toLocaleDateString(undefined, { day: 'numeric', month: 'long', timeZone: 'UTC' });
}
