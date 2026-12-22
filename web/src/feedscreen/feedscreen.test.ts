import { describe, expect, it } from 'vitest';
import type { FeedPost } from '../api/client';
import { dayHeading, grouped, pageBefore } from './feedscreen';

const post = (id: string, posted: string, pinned = false): FeedPost => ({ id, revision: 1, author: 'm1', text: id, pinned, posted, canRemove: false });
const now = new Date('2026-12-22T12:00:00');

describe('feed screen', () => {
  it('names today and yesterday and otherwise the day', () => {
    expect(dayHeading('2026-12-22T08:00:00', now)).toBe('Today');
    expect(dayHeading('2026-12-21T23:00:00', now)).toBe('Yesterday');
    expect(dayHeading('2026-12-10T09:00:00', now)).toMatch(/10/);
  });
  it('puts pinned posts first under their own heading and groups the rest by day', () => {
    const g = grouped([post('a', '2026-12-22T09:00:00'), post('b', '2026-12-22T08:00:00'), post('c', '2026-12-21T08:00:00'), post('p', '2026-12-01T08:00:00', true)], now);
    expect(g.map((x) => [x.heading, x.posts.map((p) => p.id)])).toEqual([
      ['Pinned', ['p']],
      ['Today', ['a', 'b']],
      ['Yesterday', ['c']],
    ]);
  });
  it('pages back from the oldest unpinned post', () => {
    expect(pageBefore([post('a', '2026-12-22T09:00:00'), post('c', '2026-12-21T08:00:00'), post('p', '2026-12-01T08:00:00', true)])).toBe('2026-12-21T08:00:00');
    expect(pageBefore([])).toBeUndefined();
  });
});
