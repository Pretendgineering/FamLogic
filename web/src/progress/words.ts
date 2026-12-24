// Words for the Progress Tracker. Nothing here ever says a streak was lost.
import type { Tracker } from '../api/client';

export const amount = (n: number): string => String(Math.round(n * 100) / 100);

/** "40 of 100 min", "7.5 min (goal 8)", or just the value when there is no target. */
export function standing(t: Tracker): string {
  const unit = t.unit ? ` ${t.unit}` : '';
  if (t.target === undefined) return `${amount(t.current)}${unit}`;
  return t.kind === 'count' ? `${amount(t.current)} of ${amount(t.target)}${unit}` : `${amount(t.current)}${unit} (goal ${amount(t.target)})`;
}

/** Empty when there is no run; a run is only ever good news. */
export function streakWords(n: number): string {
  if (n < 2) return '';
  return `${n} days in a row`;
}

export function percent(t: Tracker): number {
  return t.fraction === undefined ? 0 : Math.round(t.fraction * 100);
}

/** Points for a small chart: x spread across the width, y from the lowest to the highest value. */
export function chartPoints(values: number[], w: number, h: number): string {
  if (values.length < 2) return '';
  const lo = Math.min(...values);
  const hi = Math.max(...values);
  const span = hi - lo || 1;
  return values.map((v, i) => `${Math.round((i / (values.length - 1)) * w)},${Math.round(h - ((v - lo) / span) * h)}`).join(' ');
}

/** For a count the chart shows the running total; for a level, each reading. */
export function series(t: Tracker): number[] {
  if (t.kind === 'level') return t.entries.map((e) => e.value);
  let sum = 0;
  return t.entries.map((e) => (sum += e.value));
}

/** Who can see a goal, in plain words: "Only you", "Only you and Robin", "Shared with the group" or "Shared with you by Jules". */
export function whoSees(t: Tracker, name: (id: string) => string, me: string): string {
  if (t.audience === 'group') return 'Shared with the group';
  const others = (t.sharedWith ?? []).map((s) => s.member).filter((m) => m !== me);
  if (t.ownerId !== me) return `Shared with you by ${name(t.ownerId)}`;
  return others.length === 0 ? 'Only you' : `Only you and ${others.map(name).join(', ')}`;
}

/** Each person's own total, by name and never ranked by amount. */
export function breakdownRows(t: Tracker, name: (id: string) => string): { who: string; total: string }[] {
  return (t.contributions ?? []).map((c) => ({ who: name(c.member), total: amount(c.total) })).sort((a, b) => a.who.localeCompare(b.who));
}

/** "Halfway at 100 min, reached" or "Tents at 150 min". */
export function milestoneWords(m: { label: string; at: number; reached: boolean }, unit: string): string {
  return `${m.label} at ${amount(m.at)}${unit ? ` ${unit}` : ''}${m.reached ? ', reached' : ''}`;
}
