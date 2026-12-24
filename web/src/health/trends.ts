// What the Trends tab draws. Everything is worked out from the entries as typed: a figure is read as a number
// only to place it, the words beside it are the person's own, and nothing is converted between units.
import type { HealthEntry } from '../api/client';
import { metricLabel, minutesWords } from './words';

export type Pt = { t: number; v: number; shown: string; when: string };
export type Series = { name: string; points: Pt[] };
export type Chart = { kind: 'line' | 'bar'; title: string; unit: string; series: Series[]; days?: number };

const DAY = 86_400_000;
const num = (s: string): number => (/^\s*-?\d+([.,]\d+)?\s*$/.test(s) ? parseFloat(s.replace(',', '.')) : NaN);
const dayWords = (t: number) => new Date(t).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
const localDay = (t: number) => {
  const d = new Date(t);
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
};
const clean = (n: number) => String(Number(n.toFixed(2)));

function ofMetric(entries: HealthEntry[], metric: string): HealthEntry[] {
  return entries.filter((e) => e.kind === 'measure' && e.metric === metric && !Number.isNaN(new Date(e.at).getTime())).sort((a, b) => +new Date(a.at) - +new Date(b.at));
}

/** The unit of the newest entry: the one the chart is drawn in. Entries in another unit are left out. */
function newestUnit(list: HealthEntry[]): string {
  return list.length ? list[list.length - 1].unit : '';
}

/** Measurements that can be drawn as a line: at least two readings in one unit. */
export function measureOptions(entries: HealthEntry[]): { id: string; label: string }[] {
  const seen = [...new Set(entries.filter((e) => e.kind === 'measure' && e.metric).map((e) => e.metric as string))];
  return seen
    .filter((m) => {
      const list = ofMetric(entries, m);
      const unit = newestUnit(list);
      return list.filter((e) => e.unit === unit && (m === 'blood_pressure' ? /\//.test(e.value) : !Number.isNaN(num(e.value)))).length >= 2;
    })
    .map((m) => ({ id: m, label: metricLabel(m) }));
}

export function measureChart(entries: HealthEntry[], metric: string): Chart | null {
  const list = ofMetric(entries, metric);
  const unit = newestUnit(list);
  const mine = list.filter((e) => e.unit === unit);
  if (metric === 'blood_pressure') {
    const top: Pt[] = [];
    const bottom: Pt[] = [];
    for (const e of mine) {
      const m = /^\s*(\d+(?:[.,]\d+)?)\s*\/\s*(\d+(?:[.,]\d+)?)\s*$/.exec(e.value);
      if (!m) continue;
      const t = +new Date(e.at);
      top.push({ t, v: num(m[1]), shown: m[1], when: dayWords(t) });
      bottom.push({ t, v: num(m[2]), shown: m[2], when: dayWords(t) });
    }
    if (top.length < 2) return null;
    return { kind: 'line', title: 'Blood pressure', unit, series: [{ name: 'Top number', points: top }, { name: 'Bottom number', points: bottom }] };
  }
  const pts: Pt[] = [];
  for (const e of mine) {
    const v = num(e.value);
    if (Number.isNaN(v)) continue;
    const t = +new Date(e.at);
    pts.push({ t, v, shown: e.value.trim(), when: dayWords(t) });
  }
  if (pts.length < 2) return null;
  return { kind: 'line', title: metricLabel(metric), unit, series: [{ name: metricLabel(metric), points: pts }] };
}

function lastDays(days: number, now: number): number[] {
  const end = localDay(now);
  return Array.from({ length: days }, (_, i) => end - (days - 1 - i) * DAY);
}

/** Water by day, adding what was typed in the unit of the newest entry. */
export function waterChart(entries: HealthEntry[], now = Date.now(), days = 14): Chart | null {
  const list = entries.filter((e) => e.kind === 'water' && !Number.isNaN(new Date(e.at).getTime())).sort((a, b) => +new Date(a.at) - +new Date(b.at));
  const unit = newestUnit(list);
  const sums = new Map<number, number>();
  for (const e of list) {
    const v = num(e.value);
    if (e.unit !== unit || Number.isNaN(v)) continue;
    const d = localDay(+new Date(e.at));
    sums.set(d, (sums.get(d) ?? 0) + v);
  }
  const span = lastDays(days, now);
  const pts: Pt[] = span.filter((d) => sums.has(d)).map((d) => ({ t: d, v: sums.get(d)!, shown: clean(sums.get(d)!), when: dayWords(d) }));
  if (pts.length < 2) return null;
  return { kind: 'bar', title: 'Water a day', unit, series: [{ name: 'Water', points: pts }], days };
}

/** Night sleep by the day it ended; naps are left out. */
export function sleepChart(entries: HealthEntry[], now = Date.now(), days = 14): Chart | null {
  const sums = new Map<number, number>();
  for (const e of entries) {
    if (e.kind !== 'sleep' || e.nap || !e.startedAt) continue;
    const mins = (+new Date(e.at) - +new Date(e.startedAt)) / 60_000;
    if (!(mins > 0)) continue;
    const d = localDay(+new Date(e.at));
    sums.set(d, (sums.get(d) ?? 0) + mins);
  }
  const span = lastDays(days, now);
  const pts: Pt[] = span.filter((d) => sums.has(d)).map((d) => ({ t: d, v: sums.get(d)! / 60, shown: minutesWords(sums.get(d)!), when: dayWords(d) }));
  if (pts.length < 2) return null;
  return { kind: 'bar', title: 'Sleep a night', unit: 'hours', series: [{ name: 'Sleep', points: pts }], days };
}
