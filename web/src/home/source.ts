// The Data source setting of a Home tile (spec 03K): which groups a tile reads.
// The setting only names groups; every group's data still comes through that
// group's own permissions, so a group the person has lost, or a display is not
// authorized for, simply gives nothing and drops out.
import type { GroupMembership } from '../api/client';
import { usable } from '../lib/groups';

export type SourceMode = 'active' | 'groups' | 'all';
export type Source = { mode: SourceMode; groups?: string[] };

/** The Data source stored in a tile's settings; the active group when none is set or it is malformed. */
export function sourceOf(settings: Record<string, unknown> | undefined): Source {
  const s = settings?.source as { mode?: unknown; groups?: unknown } | undefined;
  if (s?.mode === 'all') return { mode: 'all' };
  if (s?.mode === 'groups' && Array.isArray(s.groups) && s.groups.every((g) => typeof g === 'string') && s.groups.length > 0) {
    return { mode: 'groups', groups: s.groups as string[] };
  }
  return { mode: 'active' };
}

/** The groups a tile reads, active group first for "all"; groups the person cannot use are left out. */
export function sourceGroups(source: Source, active: GroupMembership, all: GroupMembership[]): GroupMembership[] {
  if (source.mode === 'active') return [active];
  const live = all.filter(usable);
  if (source.mode === 'all') return [...live.filter((g) => g.groupId === active.groupId), ...live.filter((g) => g.groupId !== active.groupId)];
  const out = (source.groups ?? []).map((id) => live.find((g) => g.groupId === id)).filter((g): g is GroupMembership => !!g);
  return out.length > 0 ? out : [active];
}

/** The settings with the Data source replaced; choosing the active group removes it, since that is the default. */
export function withSource(settings: Record<string, unknown> | undefined, source: Source): Record<string, unknown> | undefined {
  const next: Record<string, unknown> = { ...(settings ?? {}) };
  if (source.mode === 'active') delete next.source;
  else next.source = source.mode === 'all' ? { mode: 'all' } : { mode: 'groups', groups: [...(source.groups ?? [])] };
  return Object.keys(next).length > 0 ? next : undefined;
}
