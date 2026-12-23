import { describe, expect, it } from 'vitest';
import type { FeedActivity, FeedPost } from '../api/client';
import { activityHref, activityText, combined, dayHeading, oldestDay, filterActivity, filterPosts, filtering, grouped, pageBefore, withReaction } from './feedscreen';

const post = (id: string, posted: string, pinned = false): FeedPost => ({ id, revision: 1, author: 'm1', text: id, pinned, posted, canRemove: false, comments: 0, reactions: [] });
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
  it('says what happened in plain words and where to open it', () => {
    const a = (kind: FeedActivity['kind'], title = 'Swim meet'): FeedActivity => ({ seq: 1, at: '2026-12-22T09:00:00', kind, recordId: 'r', title, actor: 'm1' });
    expect(activityText(a('event'), 'Robin')).toBe('Robin added the event Swim meet');
    expect(activityText(a('notice', ''), 'Robin')).toBe('Robin put up a notice');
    expect(activityText(a('task', 'Bins'), 'Robin')).toBe('Robin finished the task Bins');
    expect([a('event'), a('notice'), a('task')].map(activityHref)).toEqual(['#/calendar', '#/board', '#/tasks']);
  });
  it('mixes posts and activity newest first, with pinned posts on top', () => {
    const act: FeedActivity = { seq: 2, at: '2026-12-22T08:30:00', kind: 'event', recordId: 'r', title: 'x', actor: 'm1' };
    const c = combined([post('a', '2026-12-22T09:00:00'), post('b', '2026-12-22T08:00:00'), post('p', '2026-12-01T08:00:00', true)], [act], now);
    expect(c.map((g) => [g.heading, g.rows.map((r) => r.post?.id ?? 'activity')])).toEqual([
      ['Pinned', ['p']],
      ['Today', ['a', 'activity', 'b']],
    ]);
  });
  it('adds and takes back a reaction in the right order', () => {
    const base = [{ kind: 'love' as const, count: 2, mine: false }];
    expect(withReaction(base, 'like', true)).toEqual([{ kind: 'like', count: 1, mine: true }, { kind: 'love', count: 2, mine: false }]);
    expect(withReaction(withReaction(base, 'love', true), 'love', true)).toEqual([{ kind: 'love', count: 3, mine: true }]);
    expect(withReaction([{ kind: 'like', count: 1, mine: true }], 'like', false)).toEqual([]);
    expect(base).toEqual([{ kind: 'love', count: 2, mine: false }]);
  });
});

describe('feed filter', () => {
  const act = (seq: number, at: string, kind: FeedActivity['kind']): FeedActivity => ({ seq, at, kind, recordId: 'r' + seq, title: 't', actor: 'm1' });
  const list = [act(3, '2026-12-22T12:00:00', 'task'), act(2, '2026-12-20T12:00:00', 'event'), act(1, '2026-12-10T12:00:00', 'notice')];
  it('keeps everything when nothing is chosen', () => {
    expect(filterActivity(list, { kinds: [], from: '', by: '' })).toHaveLength(3);
    expect(filtering({ kinds: [], from: '', by: '' })).toBe(false);
  });
  it('limits to the chosen kinds and to the day onward', () => {
    expect(filterActivity(list, { kinds: ['event', 'notice'], from: '', by: '' }).map((a) => a.seq)).toEqual([2, 1]);
    expect(filterActivity(list, { kinds: [], from: '2026-12-20', by: '' }).map((a) => a.seq)).toEqual([3, 2]);
    expect(filterActivity(list, { kinds: ['notice'], from: '2026-12-20', by: '' })).toHaveLength(0);
    expect(filtering({ kinds: ['task'], from: '', by: '' })).toBe(true);
  });
  it('limits to one person and finds the oldest loaded day', () => {
    const mine = [{ ...act(4, '2026-12-23T08:00:00', 'task'), actor: 'm2' }, ...list];
    expect(filterActivity(mine, { kinds: [], from: '', by: 'm2' }).map((a) => a.seq)).toEqual([4]);
    expect(filtering({ kinds: [], from: '', by: 'm2' })).toBe(true);
    expect(oldestDay([post('a', '2026-12-22T09:00:00')], list, 'combined')).toBe('2026-12-10');
    expect(oldestDay([post('a', '2026-12-22T09:00:00')], list, 'posts')).toBe('2026-12-22');
    expect(oldestDay([], [], 'combined')).toBe('');
  });
  it('limits posts to the day onward', () => {
    const ps = [post('a', '2026-12-22T09:00:00'), post('b', '2026-12-01T09:00:00')];
    expect(filterPosts(ps, { kinds: [], from: '2026-12-15', by: '' }).map((p) => p.id)).toEqual(['a']);
  });
});
