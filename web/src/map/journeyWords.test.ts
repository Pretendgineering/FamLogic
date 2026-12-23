import { describe, expect, it } from 'vitest';
import { choiceGrants, choiceOf, etaWords } from './journeyWords';

describe('journey words', () => {
  const now = new Date('2026-12-23T10:00:00Z');
  it('says the estimate, stale, none, or that it is not shared', () => {
    expect(etaWords('2026-12-23T10:25:00Z', 'ok', now)).toBe('About 25 minutes');
    expect(etaWords('2026-12-23T10:01:00Z', 'ok', now)).toBe('About 1 minute');
    expect(etaWords('2026-12-23T09:58:00Z', 'ok', now)).toBe('Due now');
    expect(etaWords('2026-12-23T10:25:00Z', 'stale', now)).toBe('About 25 minutes, not updated for a while');
    expect(etaWords('', 'unavailable', now)).toBe('No estimate yet');
    expect(etaWords('', '', now)).toBe('ETA not shared with you');
  });
  it('maps a choice to separate grants and back', () => {
    for (const c of ['none', 'both', 'departure', 'eta'] as const) {
      const g = choiceGrants(c);
      expect(choiceOf(g.departure, g.eta)).toBe(c);
    }
    expect(choiceGrants('eta')).toEqual({ departure: false, eta: true });
  });
});
