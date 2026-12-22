// Plain words and time maths for Timelines.

/** "07:30" for minutes after midnight. */
export function hhmm(min: number): string {
  const m = ((min % 1440) + 1440) % 1440;
  return `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
}

/** Minutes after midnight for "07:30", or -1 when it is not a time. */
export function minutes(text: string): number {
  const m = /^(\d{1,2}):(\d{2})$/.exec(text.trim());
  if (!m) return -1;
  const h = Number(m[1]);
  const n = Number(m[2]);
  return h > 23 || n > 59 ? -1 : h * 60 + n;
}

export const weekdayNames = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];

/** "Mon, Tue" style summary of assigned weekdays, or the preset names. */
export function daysWords(days: number[]): string {
  const d = [...days].sort((a, b) => a - b);
  if (d.length === 0) return 'No days';
  if (d.length === 7) return 'Every day';
  if (d.join() === '0,1,2,3,4') return 'Weekdays';
  if (d.join() === '5,6') return 'Weekends';
  return d.map((x) => weekdayNames[x].slice(0, 3)).join(', ');
}

/** A block as "07:00 to 08:00", saying when it runs past midnight. */
export function spanWords(start: number, end: number): string {
  return `${hhmm(start)} to ${hhmm(end)}${end <= start ? ' (next morning)' : ''}`;
}

/** Where a block sits on a 24 hour bar, as percentages. Overnight blocks give two parts. */
export function barParts(start: number, end: number): { left: number; width: number }[] {
  const pct = (n: number) => (n / 1440) * 100;
  if (end > start) return [{ left: pct(start), width: pct(end - start) }];
  return [
    { left: pct(start), width: pct(1440 - start) },
    { left: 0, width: pct(end) },
  ];
}
