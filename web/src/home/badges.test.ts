import { describe, expect, it } from 'vitest';
import { awaitingReply, badgeGroups, badgeWords, isPast } from './badges';

const g = (id: string) => ({ groupId: id }) as never;

describe('action badges', () => {
  it('only the groups the server allows count', async () => {
    const api = { homeBadges: async (id: string) => { if (id === 'broken') throw new Error('x'); return { action: id === 'open' }; } } as never;
    const ok = await badgeGroups(api, [g('open'), g('muted'), g('broken')]);
    expect([...ok]).toEqual(['open']);
  });
  it('past times and empty times', () => {
    const now = new Date('2026-12-22T12:00:00Z');
    expect(isPast('2026-12-22T11:00:00Z', now)).toBe(true);
    expect(isPast('2026-12-22T13:00:00Z', now)).toBe(false);
    expect(isPast('', now)).toBe(false);
    expect(isPast(undefined, now)).toBe(false);
  });
  it('words carry the count', () => expect(badgeWords(2, 'overdue')).toBe('2 overdue'));
  it('only required invitations still awaiting an answer, for events ahead', () => {
    const now = new Date('2026-12-22T12:00:00Z');
    const inv = (response: string, required: boolean, start: string) => ({ response, required, start });
    expect(
      awaitingReply(
        [
          inv('awaiting', true, '2026-12-23T10:00:00Z'),
          inv('awaiting', false, '2026-12-23T10:00:00Z'),
          inv('attending', true, '2026-12-23T10:00:00Z'),
          inv('awaiting', true, '2026-12-21T10:00:00Z'),
        ],
        now,
      ),
    ).toBe(1);
  });
});
