import { describe, expect, it } from 'vitest';
import type { BoardNotice } from '../api/client';
import { audienceText, byImportance, untilText } from './boardscreen';

const n = (id: string, priority: BoardNotice['priority'], posted: string, pinned = false): BoardNotice => ({
  id, revision: 1, boardId: 'b', author: 'm', title: '', text: id, priority, pinned, posted, canRemove: false, required: false, acknowledged: false, acknowledgedBy: [],
});

describe('board screen', () => {
  it('orders pinned first, then urgent to low, then newest', () => {
    const list = [n('low', 'low', '2026-12-22T10:00:00Z'), n('old', 'normal', '2026-12-20T10:00:00Z'), n('new', 'normal', '2026-12-21T10:00:00Z'), n('urgent', 'urgent', '2026-12-19T10:00:00Z'), n('pin', 'low', '2026-12-01T10:00:00Z', true)];
    expect([...list].sort(byImportance).map((x) => x.id)).toEqual(['pin', 'urgent', 'new', 'old', 'low']);
  });
  it('says nothing for a notice that stays and a date for one that expires', () => {
    expect(untilText(undefined)).toBe('');
    expect(untilText('2026-12-24T12:00:00Z')).toMatch(/^Until .*24/);
  });
  it('describes a board audience in plain words', () => {
    expect(audienceText({ private: true, audience: { kind: 'private' } })).toBe('Only me');
    expect(audienceText({ private: false, audience: { kind: 'everyone' } })).toBe('Everyone in the group');
    expect(audienceText({ private: false, audience: { kind: 'selected' } })).toBe('Chosen people');
  });
});
