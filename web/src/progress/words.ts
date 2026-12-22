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
