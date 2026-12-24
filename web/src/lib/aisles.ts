// Pure helpers for a store's aisle order, so the screen and its tests share one definition.

/** Move the aisle at `from` to sit before the one at `to` (or to the end when `to` is -1). */
export function moveAisle(list: string[], from: number, to: number): string[] {
  if (from < 0 || from >= list.length || from === to) return list;
  const rest = list.filter((_, i) => i !== from);
  const at = to < 0 ? rest.length : to > from ? to - 1 : to;
  rest.splice(Math.max(0, Math.min(at, rest.length)), 0, list[from]);
  return rest;
}

/** Nudge one aisle a place up or down; null at either end, so the keyboard does nothing there. */
export function nudgeAisle(list: string[], i: number, dir: 'up' | 'down'): string[] | null {
  const j = dir === 'up' ? i - 1 : i + 1;
  if (i < 0 || i >= list.length || j < 0 || j >= list.length) return null;
  const out = [...list];
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

/** An aisle name as typed, or empty when it cannot be used (blank, "Other", or already there). */
export function newAisle(list: string[], typed: string): string {
  const w = typed.trim().replace(/\s+/g, ' ');
  const k = w.toLowerCase();
  if (!w || k === 'other' || list.some((x) => x.toLowerCase() === k)) return '';
  return w;
}
