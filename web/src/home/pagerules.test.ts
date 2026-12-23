import { describe, expect, it } from 'vitest';
import type { HomePageRules } from '../api/client';
import { describeRule, pickPage, ruleHolds, ruleIsComplete, usesKind, withRules } from './pagerules';

// 2026-12-21 is a Monday.
const at = (day: number, h: number, m = 0) => new Date(2026, 11, day, h, m);
const rules = (mode: HomePageRules['mode'], list: HomePageRules['rules']): HomePageRules => ({ mode, rules: list });

describe('which page the rules choose', () => {
  const morning = rules('automatic', [
    { page: 1, days: ['mon', 'tue', 'wed', 'thu', 'fri'], from: '06:30', to: '08:30' },
    { page: 2, kind: 'kind_holiday' },
    { page: 3, from: '21:00', to: '05:00' },
  ]);
  it('does nothing when off or when there are no rules', () => {
    expect(pickPage(undefined, at(21, 7), undefined, 4)).toBeNull();
    expect(pickPage(rules('off', morning.rules), at(21, 7), undefined, 4)).toBeNull();
    expect(pickPage(rules('suggest', []), at(21, 7), undefined, 4)).toBeNull();
  });
  it('chooses by weekday and time, the first match winning', () => {
    expect(pickPage(morning, at(21, 7), undefined, 4)).toBe(1); // Monday 07:00
    expect(pickPage(morning, at(21, 8, 30), undefined, 4)).toBeNull(); // the end is not included
    expect(pickPage(morning, at(26, 7), undefined, 4)).toBeNull(); // Saturday
  });
  it('chooses by the kind of day, and not when the kind is unknown', () => {
    expect(pickPage(morning, at(26, 12), 'kind_holiday', 4)).toBe(2);
    expect(pickPage(morning, at(26, 12), undefined, 4)).toBeNull();
    expect(pickPage(morning, at(26, 12), 'kind_school', 4)).toBeNull();
  });
  it('handles a window that runs past midnight', () => {
    expect(pickPage(morning, at(21, 23), undefined, 4)).toBe(3);
    expect(pickPage(morning, at(22, 2), undefined, 4)).toBe(3);
    expect(pickPage(morning, at(22, 12), undefined, 4)).toBeNull();
  });
  it('ignores a rule for a page that no longer exists', () => {
    expect(pickPage(morning, at(21, 7), undefined, 1)).toBeNull();
  });
  it('asks for the kind of day only when a rule needs it', () => {
    expect(usesKind(morning)).toBe(true);
    expect(usesKind(rules('suggest', [{ page: 0, days: ['sun'] }]))).toBe(false);
    expect(usesKind(rules('off', morning.rules))).toBe(false);
  });
  it('holds a single rule', () => {
    expect(ruleHolds({ page: 0, days: ['mon'] }, at(21, 12))).toBe(true);
    expect(ruleHolds({ page: 0, days: ['tue'] }, at(21, 12))).toBe(false);
  });
});

describe('rules kept with a layout', () => {
  const base = { columns: 4, pageRows: 4, items: [] };
  it('removes them when off and empty, and keeps them otherwise', () => {
    expect(withRules({ ...base, pageRules: rules('suggest', [{ page: 0, days: ['sun'] }]) }, rules('off', [])).pageRules).toBeUndefined();
    expect(withRules(base, rules('off', [{ page: 0, days: ['sun'] }])).pageRules?.rules).toHaveLength(1);
  });
  it('reads a rule as words and knows when it is incomplete', () => {
    expect(describeRule({ page: 0, days: ['mon', 'tue'], from: '06:30', to: '08:30' })).toBe('Mon, Tue, 06:30 to 08:30');
    expect(describeRule({ page: 0, kind: 'k' }, 'School day')).toBe('School day');
    expect(ruleIsComplete({ page: 0 })).toBe(false);
    expect(ruleIsComplete({ page: 0, kind: 'k' })).toBe(true);
  });
});
