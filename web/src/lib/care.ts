// Care Card links look like https://server/#/care/<secret>. The secret sits in
// the hash so it is never sent in a page request or kept in server logs.
import type { ProfileSection } from '../api/client';

const PREFIX = '#/care/';

export function parseCareSecret(hash: string): string | null {
  if (!hash.startsWith(PREFIX)) return null;
  const t = decodeURIComponent(hash.slice(PREFIX.length)).trim();
  return t === '' ? null : t;
}

export function careLink(origin: string, secret: string): string {
  return `${origin}/${PREFIX}${encodeURIComponent(secret)}`;
}

export interface CareTemplate {
  id: string;
  label: string;
  /** Section kinds ticked to start with; the person still chooses each detail. */
  kinds: ProfileSection['kind'][];
  /** Days until it expires, to start with. */
  days: number;
}

// Reusable starting points (06AP). Health is only ticked for people who look after the person.
export const templates: CareTemplate[] = [
  { id: 'babysitter', label: 'Babysitter', kinds: ['health', 'routines', 'family', 'likes'], days: 2 },
  { id: 'relative', label: 'Relative looking after them', kinds: ['health', 'routines', 'family', 'likes', 'school'], days: 7 },
  { id: 'teacher', label: 'Teacher or school', kinds: ['health', 'family', 'school'], days: 30 },
  { id: 'other', label: 'Someone else', kinds: [], days: 2 },
];

export const expiryChoices = [
  { days: 1, label: '1 day' },
  { days: 2, label: '2 days' },
  { days: 7, label: '1 week' },
  { days: 30, label: '30 days' },
  { days: 90, label: '90 days' },
];

export function expiresIn(days: number, now: Date): string {
  return new Date(now.getTime() + days * 86_400_000).toISOString();
}

/** One line saying where a card stands. */
export function cardStatus(c: { live: boolean; revokedAt: string; expiresAt: string }, now: Date): string {
  if (c.revokedAt) return 'Stopped';
  if (!c.live) return 'Expired';
  const left = Math.max(0, Math.ceil((Date.parse(c.expiresAt) - now.getTime()) / 3_600_000));
  return left < 48 ? `Works for ${left} more ${left === 1 ? 'hour' : 'hours'}` : `Works for ${Math.ceil(left / 24)} more days`;
}
