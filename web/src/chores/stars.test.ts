import { describe, expect, it } from 'vitest';
import type { PermissionEntry, RewardEntry, RewardItem, RewardRequest } from '../api/client';
import { allowed, entryTitle, requestStatus, stars, whyNot } from './stars';

const e = (o: Partial<RewardEntry>): RewardEntry => ({ id: 'e', memberId: 'm', amount: 1, kind: 'earn', actor: 'm', at: '', ...o });

describe('stars', () => {
  it('counts in plain words', () => {
    expect(stars(1)).toBe('1 star');
    expect(stars(0)).toBe('0 stars');
    expect(stars(-3)).toBe('-3 stars');
  });
  it('titles history entries, naming a habit or a correction', () => {
    expect(entryTitle(e({ reason: 'Dishes done' }))).toBe('Dishes done');
    expect(entryTitle(e({ kind: 'adjust', amount: -3, habitTitle: 'Toys left out', reason: 'on the stairs' }))).toBe('Toys left out');
    expect(entryTitle(e({ kind: 'reversal', reason: 'wrong child' }))).toBe('Corrected: wrong child');
    expect(entryTitle(e({ kind: 'redeem' }))).toBe('Spent on a reward');
  });
  it('says how far a reward is', () => {
    const item: RewardItem = { id: 'r', title: 'Movie', cost: 5, approval: 'required', retired: false };
    expect(whyNot(item, 5)).toBe('');
    expect(whyNot(item, 3)).toBe('2 stars to go');
    expect(whyNot({ ...item, retired: true }, 9)).toBe('No longer offered');
  });
  it('words a request and reads permissions', () => {
    const r: RewardRequest = { id: 'q', memberId: 'm', itemId: 'r', title: 'Movie', cost: 5, status: 'declined', note: 'not this week', at: '' };
    expect(requestStatus(r)).toBe('Declined: not this week');
    expect(requestStatus({ ...r, status: 'pending' })).toBe('Waiting for a grown-up');
    const entries: PermissionEntry[] = [{ area: 'rewards', action: 'approve', allowed: true, source: 'preset' }, { area: 'rewards', action: 'adjust', allowed: false, source: 'not_granted' }];
    expect(allowed(entries, 'rewards', 'approve')).toBe(true);
    expect(allowed(entries, 'rewards', 'adjust')).toBe(false);
    expect(allowed(entries, 'rewards', 'nope')).toBe(false);
  });
});
