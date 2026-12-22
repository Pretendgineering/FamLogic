// What the Bulletin Board screen shows, kept apart so it can be tested.
import type { BoardNotice } from '../api/client';

export const priorityLabel: Record<BoardNotice['priority'], string> = { urgent: 'Urgent', normal: 'Normal', low: 'Low' };

const rank: Record<BoardNotice['priority'], number> = { urgent: 0, normal: 1, low: 2 };

/** Pinned first, then urgent to low, then newest. The server sends this order; the tile merges several boards with it. */
export function byImportance(a: BoardNotice, b: BoardNotice): number {
  if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
  if (rank[a.priority] !== rank[b.priority]) return rank[a.priority] - rank[b.priority];
  return a.posted < b.posted ? 1 : a.posted > b.posted ? -1 : 0;
}

/** "Until 24 December", or nothing for a notice that stays. */
export function untilText(expires: string | undefined): string {
  if (!expires) return '';
  return `Until ${new Date(expires).toLocaleDateString([], { day: 'numeric', month: 'long' })}`;
}

/** A board's audience in plain words. */
export function audienceText(b: { private: boolean; audience: { kind: string } }): string {
  if (b.private) return 'Only me';
  return b.audience.kind === 'everyone' ? 'Everyone in the group' : 'Chosen people';
}
