// RSVP wording and small rules shared by the invitation screens (06Q).
import type { CalendarInvite } from '../api/client';

export type Response = CalendarInvite['response'];

export const responses: { id: Response; label: string }[] = [
  { id: 'attending', label: 'Attending' },
  { id: 'maybe', label: 'Maybe' },
  { id: 'not_attending', label: 'Not attending' },
];

export const responseLabel = (r: Response): string => (r === 'awaiting' ? 'Awaiting response' : (responses.find((x) => x.id === r)?.label ?? r));

/** The answer that applies to one date: its own, else the one for the whole event. */
export function answerFor(inv: CalendarInvite, occurrence: string | null): { response: Response; guests: number } {
  const d = occurrence ? inv.dates[occurrence] : undefined;
  return d ? { response: d.response, guests: d.guests } : { response: inv.response, guests: inv.guests };
}

/** "3 attending (5 with guests), 1 maybe, 2 awaiting" for the organiser. */
export function summary(list: CalendarInvite[], occurrence: string | null = null): string {
  const n: Record<string, number> = { attending: 0, maybe: 0, not_attending: 0, awaiting: 0 };
  let heads = 0;
  for (const i of list) {
    const a = answerFor(i, occurrence);
    n[a.response]++;
    if (a.response === 'attending') heads += 1 + a.guests;
  }
  const parts: string[] = [];
  if (n.attending) parts.push(`${n.attending} attending${heads !== n.attending ? ` (${heads} with guests)` : ''}`);
  if (n.maybe) parts.push(`${n.maybe} maybe`);
  if (n.not_attending) parts.push(`${n.not_attending} not attending`);
  if (n.awaiting) parts.push(`${n.awaiting} awaiting`);
  return parts.join(', ');
}

/** An RFC 3339 instant as the value of a datetime-local input, in the viewer's own time. */
export function toLocalInput(iso: string | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** A datetime-local value as an RFC 3339 instant, or null when empty. */
export const fromLocalInput = (v: string): string | null => (v ? new Date(v).toISOString() : null);

/** "Answer by Mon 28 Dec, 9:00 AM", or empty without a deadline. */
export function answerByText(iso: string | undefined): string {
  if (!iso) return '';
  const d = new Date(iso);
  return `Answer by ${d.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' })}, ${d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}`;
}
