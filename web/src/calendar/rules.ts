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

/** The reminder times the editor offers, as minutes before the event starts. */
export const reminderChoices = [
  { minutes: 0, label: 'When it starts' },
  { minutes: 5, label: '5 minutes before' },
  { minutes: 15, label: '15 minutes before' },
  { minutes: 30, label: '30 minutes before' },
  { minutes: 60, label: '1 hour before' },
  { minutes: 1440, label: '1 day before' },
  { minutes: 10080, label: '1 week before' },
] as const;

/** A stored reminder that is not one of the choices, in words, so it is never hidden or lost. */
export function reminderLabel(minutes: number): string {
  const known = reminderChoices.find((c) => c.minutes === minutes);
  if (known) return known.label;
  if (minutes % 1440 === 0) return `${minutes / 1440} days before`;
  if (minutes % 60 === 0) return `${minutes / 60} hours before`;
  return `${minutes} minutes before`;
}

/** Turn one reminder on or off, keeping the list sorted and without repeats. */
export function toggleReminder(list: number[], minutes: number, on: boolean): number[] {
  const rest = list.filter((m) => m !== minutes);
  return (on ? [...rest, minutes] : rest).sort((a, b) => a - b);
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
