import { expect, test } from 'vitest';
import type { GroupMembership } from '../api/client';
import { chooseActive, usable, whyUnavailable } from './groups';

const g = (id: string, over: Partial<GroupMembership> = {}): GroupMembership => ({
  groupId: id,
  groupName: id,
  membershipId: 'm_' + id,
  displayName: 'Jules',
  isGroupAdmin: false,
  archived: false,
  suspended: false,
  deletionState: '',
  ...over,
});

test('the remembered group wins when it is still usable', () => {
  expect(chooseActive([g('cedar'), g('lake')], 'lake')?.groupId).toBe('lake');
});

test('an unusable or forgotten group falls back to the first usable one', () => {
  expect(chooseActive([g('cedar', { suspended: true }), g('lake')], 'cedar')?.groupId).toBe('lake');
  expect(chooseActive([g('cedar'), g('lake')], 'gone')?.groupId).toBe('cedar');
  expect(chooseActive([g('cedar', { archived: true })], null)).toBeNull();
});

test('each unavailable state has its own plain explanation', () => {
  expect(usable(g('a'))).toBe(true);
  expect(whyUnavailable(g('a'))).toBeNull();
  expect(whyUnavailable(g('a', { suspended: true }))).toMatch(/suspended/);
  expect(whyUnavailable(g('a', { archived: true }))).toMatch(/archived/);
  expect(whyUnavailable(g('a', { deletionState: 'requested' }))).toMatch(/second admin/);
  expect(whyUnavailable(g('a', { deletionState: 'recovering' }))).toMatch(/restored/);
});
