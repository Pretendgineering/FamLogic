import type { components } from '../api/schema.gen';

export type Preview = components['schemas']['QuickAddPreview'];

/** What the person has settled in the preview. The server only proposes. */
export type Draft = {
  destination: 'task' | 'event';
  title: string;
  date: string; // YYYY-MM-DD
  time: string; // HH:MM
  repeat: string;
  people: string[]; // membership ids
};

export const draftFrom = (p: Preview): Draft => ({
  destination: p.destination,
  title: p.title,
  date: p.date ?? '',
  time: p.time ?? '',
  repeat: p.repeat ?? '',
  people: p.people ?? [],
});

/** What still has to be settled before Save is allowed. Empty means ready. */
export function missing(p: Preview, d: Draft): string[] {
  const out: string[] = [];
  if (!d.title.trim()) out.push('a title');
  const asked = new Set((p.questions ?? []).map((q) => q.field));
  if (d.destination === 'event' && !d.date) out.push('a day');
  if (d.destination === 'event' && !d.time) out.push('a time');
  if (asked.has('date') && !d.date) out.push('a day');
  if (asked.has('time') && !d.time) out.push('a time');
  if (asked.has('person') && d.people.length === 0) out.push('who it is for');
  return [...new Set(out)];
}

const pad = (n: number) => String(n).padStart(2, '0');
const local = (date: string, time: string) => `${date}T${time}:00`;

/** An hour after the start, in the same local form (Proposed default). */
export function eventEnd(date: string, time: string): string {
  const [y, m, day] = date.split('-').map(Number);
  const [h, mi] = time.split(':').map(Number);
  const e = new Date(Date.UTC(y, m - 1, day, h + 1, mi));
  return `${e.getUTCFullYear()}-${pad(e.getUTCMonth() + 1)}-${pad(e.getUTCDate())}T${pad(e.getUTCHours())}:${pad(e.getUTCMinutes())}:00`;
}

export type TaskBody = components['schemas']['CreateTaskRequest'];
export type EventBody = components['schemas']['CreateCalendarEventRequest'];

/** A task due that day; with no time it is due at the end of the day (Proposed). */
export function taskBody(d: Draft, changeId: string): TaskBody {
  const due = d.date ? new Date(local(d.date, d.time || '23:59')).toISOString().replace('.000Z', 'Z') : undefined;
  return {
    title: d.title.trim(),
    due,
    assignees: d.people.length ? d.people : undefined,
    repeat: d.repeat && due ? { rule: d.repeat } : undefined,
    changeId,
  };
}

export function eventBody(d: Draft, calendarId: string, zone: string, changeId: string): EventBody {
  return {
    calendarId,
    title: d.title.trim(),
    start: local(d.date, d.time),
    end: eventEnd(d.date, d.time),
    zone,
    rule: d.repeat || undefined,
    changeId,
  };
}
