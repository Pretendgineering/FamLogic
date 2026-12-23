import { describe, expect, it } from 'vitest';
import type { Tracker } from '../api/client';
import { breakdownRows, chartPoints, milestoneWords, percent, series, standing, streakWords, whoSees } from './words';

const t = (over: Partial<Tracker>): Tracker => ({ id: 'a', ownerId: 'm', name: 'Reading', unit: 'min', kind: 'count', direction: 'up', audience: 'private', canAdd: true, canEdit: true, current: 40, reached: false, streak: 0, entries: [], ...over });

describe('Progress words', () => {
  it('says where a count and a level stand', () => {
    expect(standing(t({ target: 100 }))).toBe('40 of 100 min');
    expect(standing(t({ kind: 'level', current: 7.5, target: 8 }))).toBe('7.5 min (goal 8)');
    expect(standing(t({}))).toBe('40 min');
  });
  it('mentions a streak only when it is good news', () => {
    expect(streakWords(0)).toBe('');
    expect(streakWords(1)).toBe('');
    expect(streakWords(5)).toBe('5 days in a row');
  });
  it('turns the fraction into a percent', () => {
    expect(percent(t({ fraction: 0.4 }))).toBe(40);
    expect(percent(t({}))).toBe(0);
  });
  it('charts a running total for a count and readings for a level', () => {
    const entries = [{ id: '1', day: 'd', value: 10, by: 'm' }, { id: '2', day: 'd', value: 30, by: 'm' }];
    expect(series(t({ entries }))).toEqual([10, 40]);
    expect(series(t({ kind: 'level', entries }))).toEqual([10, 30]);
    expect(chartPoints([1], 100, 20)).toBe('');
    expect(chartPoints([0, 10], 100, 20)).toBe('0,20 100,0');
  });
});

describe('shared goals', () => {
  const names: Record<string, string> = { m: 'Robin', c: 'Casey', j: 'Jules' };
  const name = (id: string) => names[id] ?? 'Someone';
  it('says who can see a goal', () => {
    expect(whoSees(t({}), name, 'm')).toBe('Only you');
    expect(whoSees(t({ sharedWith: [{ member: 'c', canAdd: true }, { member: 'j', canAdd: false }] }), name, 'm')).toBe('Only you and Casey, Jules');
    expect(whoSees(t({ sharedWith: [{ member: 'c', canAdd: true }] }), name, 'c')).toBe('Shared with you by Robin');
    expect(whoSees(t({ audience: 'group' }), name, 'm')).toBe('Shared with the group');
  });
  it('lists totals by name, never by amount', () => {
    const rows = breakdownRows(t({ contributions: [{ member: 'c', total: 120 }, { member: 'j', total: 5 }] }), name);
    expect(rows.map((r) => r.who)).toEqual(['Casey', 'Jules']);
  });
  it('words a milestone', () => {
    expect(milestoneWords({ label: 'Halfway', at: 100, reached: true }, 'min')).toBe('Halfway at 100 min, reached');
    expect(milestoneWords({ label: 'Tents', at: 150, reached: false }, '')).toBe('Tents at 150');
  });
});
