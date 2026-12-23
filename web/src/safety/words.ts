import type { SafetyAlert } from '../api/client';

export const dayNames = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

/** Minutes after midnight as a 24-hour time. */
export function minutesToTime(m: number): string {
  const h = Math.floor(m / 60) % 24;
  return `${String(h).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
}

/** A typed "HH:MM" as minutes after midnight, or undefined when it is not a time. */
export function timeToMinutes(v: string): number | undefined {
  const m = /^(\d{1,2}):(\d{2})$/.exec(v.trim());
  if (!m) return undefined;
  const h = Number(m[1]);
  const mi = Number(m[2]);
  return h < 24 && mi < 60 ? h * 60 + mi : undefined;
}

/** What an alert says in words. It never claims delivery, a response or that help is coming. */
export function alertLine(a: Pick<SafetyAlert, 'kind' | 'subject' | 'subjectId'>, me: string): string {
  const who = a.subject === me ? 'You' : a.subject;
  return a.kind === 'missed_arrival' ? `${who} did not check in by the end of the arrival window` : `${who} checked in`;
}
