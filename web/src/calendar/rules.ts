// The repeat choices the editor offers, as RFC 5545 rules. Weekly, monthly and
// yearly follow the date the event starts on, so no weekday or day is asked for.
export const repeats = [
  { id: 'none', label: 'Does not repeat', rule: '' },
  { id: 'daily', label: 'Every day', rule: 'FREQ=DAILY' },
  { id: 'weekly', label: 'Every week', rule: 'FREQ=WEEKLY' },
  { id: 'weekdays', label: 'Every weekday', rule: 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR' },
  { id: 'monthly', label: 'Every month', rule: 'FREQ=MONTHLY' },
  { id: 'yearly', label: 'Every year', rule: 'FREQ=YEARLY' },
] as const;

export function repeatIdOf(rule: string): string {
  const r = repeats.find((x) => x.rule === rule);
  return r ? r.id : rule ? 'custom' : 'none';
}
export function ruleOf(id: string, current = ''): string {
  if (id === 'custom') return current;
  return repeats.find((x) => x.id === id)?.rule ?? '';
}

/** "2026-12-25T09:00:00" or "2026-12-25" to what a date or datetime-local input holds. */
export function toInput(wall: string, allDay: boolean): string {
  return allDay ? wall.slice(0, 10) : wall.slice(0, 16);
}
/** What an input holds back to the wall-clock form the server stores. */
export function fromInput(v: string, allDay: boolean): string {
  if (!v) return '';
  return allDay ? v.slice(0, 10) : v.length === 16 ? `${v}:00` : v;
}
/** An hour after a start, for a default end, in the same input form. */
export function plusHour(v: string, allDay: boolean): string {
  if (!v) return '';
  if (allDay) return v;
  const d = new Date(`${v}:00Z`);
  d.setUTCHours(d.getUTCHours() + 1);
  return d.toISOString().slice(0, 16);
}
