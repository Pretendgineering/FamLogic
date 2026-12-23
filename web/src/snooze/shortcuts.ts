// Snooze shortcuts (XC-SNOOZE). Each person keeps their own list in the setting `snooze.shortcuts`, a comma-separated list of the ids below.
// The times are Proposed: evening is 18:00, the next morning and a week's start are 08:00, the weekend is Saturday 09:00, all in the device's own time zone.
export type Shortcut = { id: string; label: string; at: (now: Date) => Date };

const at = (d: Date, h: number, m = 0) => {
  const x = new Date(d);
  x.setHours(h, m, 0, 0);
  return x;
};
const addDays = (d: Date, n: number) => {
  const x = new Date(d);
  x.setDate(x.getDate() + n);
  return x;
};
const nextDay = (now: Date, day: number, h: number) => {
  const gap = (day - now.getDay() + 7) % 7 || 7;
  return at(addDays(now, gap), h);
};

export const SHORTCUTS: Shortcut[] = [
  { id: 'in1h', label: 'In an hour', at: (n) => new Date(n.getTime() + 3600_000) },
  { id: 'in3h', label: 'In three hours', at: (n) => new Date(n.getTime() + 3 * 3600_000) },
  { id: 'evening', label: 'This evening', at: (n) => (n < at(n, 18) ? at(n, 18) : at(addDays(n, 1), 18)) },
  { id: 'tomorrow', label: 'Tomorrow morning', at: (n) => at(addDays(n, 1), 8) },
  { id: 'weekend', label: 'This weekend', at: (n) => (n.getDay() === 6 && n < at(n, 9) ? at(n, 9) : n.getDay() === 0 ? at(addDays(n, 6), 9) : nextDay(n, 6, 9)) },
  { id: 'nextweek', label: 'Next week', at: (n) => nextDay(n, 1, 8) },
];
export const DEFAULT_SHORTCUTS = 'in1h,evening,tomorrow,weekend';

// The person's list, in their order. Unknown ids are dropped; an empty result falls back to the usual four.
export function chosen(value: string | null | undefined): Shortcut[] {
  const ids = (value ?? DEFAULT_SHORTCUTS).split(',').map((x) => x.trim());
  const out: Shortcut[] = [];
  for (const id of ids) {
    const s = SHORTCUTS.find((x) => x.id === id);
    if (s && !out.includes(s)) out.push(s);
  }
  return out.length ? out : chosen(DEFAULT_SHORTCUTS);
}
export const toValue = (list: Shortcut[]) => list.map((s) => s.id).join(',');
