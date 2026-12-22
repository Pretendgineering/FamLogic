import { describe, expect, it } from 'vitest';
import type { ChoreOccurrence, ChoreTrade } from '../api/client';
import { canClaim, canOffer, canRelease, earned, tradeLine, tradeStatus, waitingNote, whoFor, wallClock } from './labels';

const names = new Map([['m1', 'Robin'], ['m2', 'Casey']]);
const occ = (o: Partial<ChoreOccurrence>): ChoreOccurrence => ({ id: 'o', choreId: 'c', title: 'Bins', key: 'k', mode: 'shared', status: 'open', startsAt: '', dueAt: '', opensAt: '', ...o });

describe('chore labels', () => {
  it('says who a chore is for', () => {
    expect(whoFor(occ({ assignee: 'm1' }), 'm1', names)).toBe('You');
    expect(whoFor(occ({ assignee: 'm2' }), 'm1', names)).toBe('Casey');
    expect(whoFor(occ({ assignee: 'm2', substituteFor: 'm1' }), 'm1', names)).toBe('Casey (for Robin)');
    expect(whoFor(occ({ mode: 'open' }), 'm1', names)).toBe('Nobody yet. Claim it');
    expect(whoFor(occ({}), 'm1', names)).toBe('Anyone');
  });
  it('offers claim, release and trade only where they apply', () => {
    expect(canClaim(occ({ mode: 'open' }))).toBe(true);
    expect(canClaim(occ({ mode: 'open', assignee: 'm2' }))).toBe(false);
    expect(canClaim(occ({ mode: 'shared' }))).toBe(false);
    expect(canRelease(occ({ mode: 'open', assignee: 'm1' }), 'm1')).toBe(true);
    expect(canRelease(occ({ mode: 'open', assignee: 'm2' }), 'm1')).toBe(false);
    expect(canOffer(occ({ mode: 'open', assignee: 'm1' }), 'm1')).toBe(true);
    expect(canOffer(occ({ mode: 'shared', assignee: 'm1' }), 'm1')).toBe(false);
    expect(canOffer(occ({ mode: 'fixed', assignee: 'm2' }), 'm1')).toBe(false);
    expect(canOffer(occ({ mode: 'fixed', assignee: 'm1', status: 'completed' }), 'm1')).toBe(false);
  });
  it('says what waits for a grown-up and what was earned', () => {
    const c = { id: 'c', performers: ['m1'], recordedBy: 'm1', onBehalf: false, at: '', stars: 3, starsState: 'pending' as const, bonusStars: 2, bonusState: 'pending' as const };
    expect(waitingNote(occ({ completion: c }))).toBe('3 stars wait for a grown-up to check it; a bonus of 2 waits for a grown-up');
    expect(earned(occ({ completion: c }))).toBe('');
    expect(earned(occ({ completion: { ...c, starsState: 'paid', bonusState: 'paid' } }))).toBe('5 stars earned');
    expect(waitingNote(occ({}))).toBe('');
  });
  it('words a trade and its state', () => {
    const t: ChoreTrade = { id: 't', occurrenceId: 'o', choreId: 'c', title: 'Bins', offerer: 'm2', recipient: 'm1', amount: 1, status: 'accepted', needsGuardian: true, createdAt: '', expiresAt: '', responsible: 'm2' };
    expect(tradeLine(t, 'm1', names)).toBe('Casey offers Bins for 1 star to you');
    expect(tradeStatus(t)).toContain('waiting for a grown-up');
    expect(tradeStatus({ ...t, status: 'rejected' })).toContain('stays as it was');
  });
  it('keeps the start as wall-clock seconds', () => {
    expect(wallClock('2026-12-22T09:00')).toBe('2026-12-22T09:00:00');
  });
});
