// Pure helpers for a trip's itinerary: grouping by day and working out a new order for the
// server, which wants every stop once, in order, each with the day it now sits on.
import type { TripStop } from '../api/client';

export interface DayGroup {
  /** 2026-12-21, or empty for stops with no day yet. */
  day: string;
  stops: TripStop[];
}

/** Scheduled days in order, then the unscheduled stops; a day with no stops is not listed. */
export function groupByDay(stops: TripStop[]): DayGroup[] {
  const by = new Map<string, TripStop[]>();
  for (const s of stops) by.set(s.day, [...(by.get(s.day) ?? []), s]);
  const days = [...by.keys()].filter((d) => d !== '').sort();
  const out = days.map((d) => ({ day: d, stops: by.get(d)! }));
  if (by.has('')) out.push({ day: '', stops: by.get('')! });
  return out;
}

/** Every day from first to last, so a stop can be dropped on an empty day. Empty when undated. */
export function tripDays(start: string, end: string): string[] {
  if (!start || !end) return [];
  const out: string[] = [];
  const a = new Date(start + 'T00:00:00Z');
  const b = new Date(end + 'T00:00:00Z');
  for (let d = a; d <= b && out.length < 367; d = new Date(d.getTime() + 86400000)) out.push(d.toISOString().slice(0, 10));
  return out;
}

export type Placed = { id: string; day: string };

/**
 * Move one stop to sit before another (or at the end of a day when `before` is empty), on that
 * day. The result lists every stop once, in the order the server keeps: scheduled days first.
 */
export function moveStop(stops: TripStop[], id: string, day: string, before: string): Placed[] {
  const rest = stops.filter((s) => s.id !== id).map((s) => ({ id: s.id, day: s.day }));
  const moved = { id, day };
  let at = before ? rest.findIndex((s) => s.id === before) : -1;
  if (at < 0) {
    // After the last stop of that day, or after the last stop of the days before it.
    let last = -1;
    rest.forEach((s, i) => {
      if (s.day === day || (day !== '' && s.day !== '' && s.day < day)) last = i;
    });
    at = last + 1;
  }
  rest.splice(at, 0, moved);
  return rest;
}

/** Alt and an arrow: one place earlier or later; across the edge of a day it joins the neighbour's day. */
export function nudgeStop(stops: TripStop[], id: string, dir: 'up' | 'down'): Placed[] | null {
  const i = stops.findIndex((s) => s.id === id);
  const j = dir === 'up' ? i - 1 : i + 1;
  if (i < 0 || j < 0 || j >= stops.length) return null;
  const list = stops.map((s) => ({ id: s.id, day: s.day }));
  const [a, b] = [list[i], list[j]];
  if (a.day === b.day) {
    list[i] = b;
    list[j] = a;
    return list;
  }
  // Crossing into another day: the stop takes that day and sits at its edge.
  return moveStop(stops, id, b.day, dir === 'up' ? '' : stops[j].id).map((p) => p);
}
