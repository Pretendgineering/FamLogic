// Dates and drag targets for the meal plan.

/** "2026-12-21" for a local date. */
export function iso(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** The Monday of the week holding the given local date. */
export function weekStart(d: Date): Date {
  const x = new Date(d.getFullYear(), d.getMonth(), d.getDate());
  x.setDate(x.getDate() - ((x.getDay() + 6) % 7));
  return x;
}

/** The seven days from a Monday, as ISO dates. */
export function weekDays(start: Date): string[] {
  return Array.from({ length: 7 }, (_, i) => iso(new Date(start.getFullYear(), start.getMonth(), start.getDate() + i)));
}

/** The ISO date a number of days after another ISO date. */
export function addDays(day: string, n: number): string {
  const [y, m, d] = day.split('-').map(Number);
  return iso(new Date(y, m - 1, d + n));
}

/** "Mon 21 Dec" for an ISO date. */
export function dayLabel(day: string): string {
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y, m - 1, d).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
}

/** Where an Alt+arrow key sends a meal: left and right change the day, up and down the slot. */
export function nudge(days: string[], slots: string[], day: string, slot: string, key: string): { day: string; slot: string } | null {
  const di = days.indexOf(day);
  const si = slots.indexOf(slot);
  if (di < 0 || si < 0) return null;
  const nd = key === 'ArrowLeft' ? di - 1 : key === 'ArrowRight' ? di + 1 : di;
  const ns = key === 'ArrowUp' ? si - 1 : key === 'ArrowDown' ? si + 1 : si;
  if (nd < 0 || nd >= days.length || ns < 0 || ns >= slots.length || (nd === di && ns === si)) return null;
  return { day: days[nd], slot: slots[ns] };
}
