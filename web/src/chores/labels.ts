// Plain words for chores: who it is for, what is waiting, what a trade needs.
import type { ChoreOccurrence, ChoreTrade } from '../api/client';

export const modeLabels: Record<string, string> = {
  fixed: 'One person',
  individual: 'Each person',
  shared: 'Anyone',
  collaborative: 'Everyone together',
  open: 'First to claim',
  rotating: 'Takes turns',
  random: 'Picked at random',
};

/** Who an occurrence is for, in a few words. `names` maps a membership to a name. */
export function whoFor(o: ChoreOccurrence, me: string, names: Map<string, string>): string {
  if (o.assignee) {
    const n = o.assignee === me ? 'You' : (names.get(o.assignee) ?? 'Someone');
    if (o.substituteFor) return `${n} (for ${names.get(o.substituteFor) ?? 'someone'})`;
    return n;
  }
  if (o.mode === 'open') return 'Nobody yet. Claim it';
  return 'Anyone';
}

export function canClaim(o: ChoreOccurrence): boolean {
  return o.status === 'open' && o.mode === 'open' && !o.assignee;
}
export function canRelease(o: ChoreOccurrence, me: string): boolean {
  return o.status === 'open' && o.mode === 'open' && o.assignee === me;
}
/** Only a chore with one named person can be offered, and only by the person holding it. */
export function canOffer(o: ChoreOccurrence, me: string): boolean {
  return o.status === 'open' && o.assignee === me && ['fixed', 'rotating', 'random', 'open'].includes(o.mode ?? '');
}

/** What is waiting on a grown-up for a finished chore, if anything. */
export function waitingNote(o: ChoreOccurrence): string {
  const c = o.completion;
  if (!c) return '';
  const parts: string[] = [];
  if (c.starsState === 'pending') parts.push(`${c.stars ?? 0} stars wait for a grown-up to check it`);
  if (c.bonusState === 'pending') parts.push(`a bonus of ${c.bonusStars ?? 0} waits for a grown-up`);
  if (c.starsState === 'declined' || c.bonusState === 'declined') parts.push('a grown-up did not credit the stars');
  return parts.join('; ');
}

export function earned(o: ChoreOccurrence): string {
  const c = o.completion;
  if (!c) return '';
  const n = (c.starsState === 'paid' ? (c.stars ?? 0) : 0) + (c.bonusState === 'paid' ? (c.bonusStars ?? 0) : 0);
  return n > 0 ? `${n} ${n === 1 ? 'star' : 'stars'} earned` : '';
}

export function tradeLine(t: ChoreTrade, me: string, names: Map<string, string>): string {
  const n = (id: string) => (id === me ? 'You' : (names.get(id) ?? 'Someone'));
  const stars = t.amount ? ` for ${t.amount} ${t.amount === 1 ? 'star' : 'stars'}` : '';
  const verb = t.offerer === me ? 'offer' : 'offers';
  return `${n(t.offerer)} ${verb} ${t.title}${stars} to ${t.recipient === me ? 'you' : n(t.recipient)}`;
}

export function tradeStatus(t: ChoreTrade): string {
  switch (t.status) {
    case 'offered':
      return 'Waiting for an answer';
    case 'accepted':
      return 'Agreed, waiting for a grown-up. It stays with the first person until then';
    case 'effective':
      return 'Done';
    case 'declined':
      return 'Turned down';
    case 'withdrawn':
      return 'Taken back';
    case 'expired':
      return 'Ran out of time';
    case 'rejected':
      return 'A grown-up said no. It stays as it was';
    case 'void':
      return 'The chore changed first, so nothing moved';
    default:
      return 'Given back by a grown-up';
  }
}

/** A repeat choice to the RRULE the server stores. */
export const repeats: { id: string; label: string; rule: string }[] = [
  { id: 'daily', label: 'Every day', rule: 'FREQ=DAILY' },
  { id: 'weekdays', label: 'Every weekday', rule: 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR' },
  { id: 'weekly', label: 'Every week', rule: 'FREQ=WEEKLY' },
  { id: 'monthly', label: 'Every month', rule: 'FREQ=MONTHLY' },
];

/** A datetime-local value to the wall-clock the server wants for a chore's start. */
export function wallClock(local: string): string {
  return local.length === 16 ? `${local}:00` : local;
}
