// Plain words for stars: what an entry in the history means, and what a reward costs.
import type { PermissionEntry, RewardEntry, RewardItem, RewardRequest } from '../api/client';

export const allowed = (entries: PermissionEntry[], area: string, action: string): boolean => entries.some((e) => e.area === area && e.action === action && e.allowed);

export const stars = (n: number): string => `${n} ${Math.abs(n) === 1 ? 'star' : 'stars'}`;

export function entryTitle(e: RewardEntry): string {
  if (e.habitTitle) return e.habitTitle;
  switch (e.kind) {
    case 'earn':
      return e.reason || 'Earned';
    case 'bonus':
      return e.reason || 'Bonus';
    case 'redeem':
      return e.reason || 'Spent on a reward';
    case 'reversal':
      return `Corrected: ${e.reason || 'a mistake'}`;
    default:
      return e.reason || 'Changed by a grown-up';
  }
}

/** Why a reward cannot be asked for yet, or empty if it can. */
export function whyNot(item: RewardItem, balance: number): string {
  if (item.retired) return 'No longer offered';
  return balance >= item.cost ? '' : `${stars(item.cost - balance)} to go`;
}

export function requestStatus(r: RewardRequest): string {
  switch (r.status) {
    case 'pending':
      return 'Waiting for a grown-up';
    case 'approved':
      return 'Approved';
    case 'declined':
      return r.note ? `Declined: ${r.note}` : 'Declined';
    default:
      return 'Cancelled';
  }
}
