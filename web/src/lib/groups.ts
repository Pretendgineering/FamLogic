import type { GroupMembership } from '../api/client';

const KEY = 'famlogic.activeGroup';

export function loadActive(store: { getItem(k: string): string | null }): string | null {
  return store.getItem(KEY);
}

export function saveActive(store: { setItem(k: string, v: string): void }, groupId: string): void {
  store.setItem(KEY, groupId);
}

/** A group someone can use right now: not suspended, not archived, not being deleted. */
export function usable(g: GroupMembership): boolean {
  return !g.suspended && !g.archived && g.deletionState === '';
}

/** The group to show: the remembered one if it is still there and usable, else the first usable one. */
export function chooseActive(groups: GroupMembership[], remembered: string | null): GroupMembership | null {
  const live = groups.filter(usable);
  return live.find((g) => g.groupId === remembered) ?? live[0] ?? null;
}

/** Plain words for why a group cannot be used, or null when it can. */
export function whyUnavailable(g: GroupMembership): string | null {
  if (g.suspended) return 'Your membership is not active yet. It is suspended, or waiting for a group admin to approve you.';
  if (g.deletionState === 'requested') return 'Waiting for a second admin to approve deleting this group.';
  if (g.deletionState === 'recovering') return 'This group was deleted and can still be restored.';
  if (g.archived) return 'This group is archived. It is read-only until an admin reactivates it.';
  return null;
}
