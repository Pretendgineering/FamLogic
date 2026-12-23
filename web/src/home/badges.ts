// Action badges on Home tiles (06D, IDEA-024): they mark only what needs this
// person, which is overdue or waiting on them. An ordinary list or an unread
// count never raises one, and a group the person has muted raises none. The
// server says which groups may show them; each count here only covers those.
import type { Api, GroupMembership } from '../api/client';

/** The groups where action badges are allowed. A group that cannot answer shows none. */
export async function badgeGroups(api: Api, sources: GroupMembership[]): Promise<Set<string>> {
  const answers = await Promise.allSettled(sources.map(async (g) => ((await api.homeBadges(g.groupId)).action ? g.groupId : null)));
  const ok = new Set<string>();
  for (const a of answers) if (a.status === 'fulfilled' && a.value) ok.add(a.value);
  return ok;
}

/** Whether an RFC 3339 time (empty means none) has passed. */
export const isPast = (when: string | undefined, now: Date): boolean => !!when && new Date(when).getTime() < now.getTime();

/** The badge words: a count and what it counts, never colour alone. */
export function badgeWords(count: number, what: string): string {
  return `${count} ${what}`;
}

/** Invitations still waiting on this person's answer, for events that have not started. Optional invitations never badge. */
export function awaitingReply(list: { response: string; required: boolean; start: string }[], now: Date): number {
  return list.filter((i) => i.response === 'awaiting' && i.required && new Date(i.start).getTime() > now.getTime()).length;
}
