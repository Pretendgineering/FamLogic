import { describe, expect, it } from 'vitest';
import type { GroupMembership } from '../api/client';
import { sourceGroups, sourceOf, withSource } from './source';

const g = (groupId: string, extra: Partial<GroupMembership> = {}) => ({ groupId, groupName: groupId, membershipId: `m-${groupId}`, displayName: 'Jules', isGroupAdmin: false, archived: false, suspended: false, deletionState: '', ...extra }) as GroupMembership;
const cedar = g('cedar');
const lake = g('lake');
const lost = g('old', { suspended: true });

describe('tile data source', () => {
  it('defaults to the active group and ignores malformed settings', () => {
    expect(sourceOf(undefined)).toEqual({ mode: 'active' });
    expect(sourceOf({ source: { mode: 'groups', groups: [] } })).toEqual({ mode: 'active' });
    expect(sourceOf({ source: { mode: 'nope' } })).toEqual({ mode: 'active' });
    expect(sourceOf({ source: { mode: 'groups', groups: ['lake'] } })).toEqual({ mode: 'groups', groups: ['lake'] });
    expect(sourceOf({ source: { mode: 'all' } })).toEqual({ mode: 'all' });
  });
  it('reads the active group, chosen groups or every usable group, active first', () => {
    const all = [lake, cedar, lost];
    expect(sourceGroups({ mode: 'active' }, cedar, all)).toEqual([cedar]);
    expect(sourceGroups({ mode: 'all' }, cedar, all)).toEqual([cedar, lake]);
    expect(sourceGroups({ mode: 'groups', groups: ['lake', 'old'] }, cedar, all)).toEqual([lake]);
  });
  it('falls back to the active group when every chosen group is gone', () => {
    expect(sourceGroups({ mode: 'groups', groups: ['old'] }, cedar, [cedar, lost])).toEqual([cedar]);
  });
  it('stores the source without disturbing other settings', () => {
    expect(withSource({ board: 'b1' }, { mode: 'all' })).toEqual({ board: 'b1', source: { mode: 'all' } });
    expect(withSource({ source: { mode: 'all' } }, { mode: 'active' })).toBeUndefined();
    expect(withSource(undefined, { mode: 'groups', groups: ['lake'] })).toEqual({ source: { mode: 'groups', groups: ['lake'] } });
  });
});
