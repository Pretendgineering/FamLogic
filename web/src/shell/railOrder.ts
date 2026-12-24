// The order of the places in the left bar, chosen in this browser only. A place the person has not
// placed yet (one added later) goes after the ones they have, in its usual order; the places at the
// foot of the rail stay where they are.
import type { Place } from './places';

const KEY = 'famlogic.rail';
export const RAIL_EVENT = 'famlogic:rail';

export function readRail(s: Pick<Storage, 'getItem'>): string[] {
  try {
    const v = JSON.parse(s.getItem(KEY) ?? '[]');
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}

export function saveRail(s: Pick<Storage, 'setItem' | 'removeItem'>, ids: string[] | null) {
  if (ids === null) s.removeItem(KEY);
  else s.setItem(KEY, JSON.stringify(ids));
}

/** The movable places in the order to show, given the saved order. */
export function orderIds(movable: readonly Place[], saved: readonly string[]): string[] {
  const usual = [...movable].sort((a, b) => a.rail - b.rail).map((p) => p.id);
  const known = saved.filter((id) => usual.includes(id));
  return [...known, ...usual.filter((id) => !known.includes(id))];
}

/** The same places with their rail positions renumbered to the saved order. */
export function withRailOrder(all: readonly Place[], saved: readonly string[]): Place[] {
  const ids = orderIds(all.filter((p) => !p.foot), saved);
  return all.map((p) => (p.foot ? p : { ...p, rail: ids.indexOf(p.id) + 1 }));
}

/** Move one id to a new index, the others making way. */
export function moveTo(ids: readonly string[], id: string, to: number): string[] {
  const from = ids.indexOf(id);
  if (from < 0) return [...ids];
  const out = ids.filter((x) => x !== id);
  out.splice(Math.max(0, Math.min(out.length, to)), 0, id);
  return out;
}
