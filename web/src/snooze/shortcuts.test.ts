import { describe, expect, it } from 'vitest';
import { chosen, SHORTCUTS, toValue } from './shortcuts';

const pick = (id: string, now: Date) => SHORTCUTS.find((s) => s.id === id)!.at(now);
describe('snooze shortcuts', () => {
  it('puts evening off to the next day once it has passed', () => {
    expect(pick('evening', new Date(2026, 11, 23, 10)).getDate()).toBe(23);
    expect(pick('evening', new Date(2026, 11, 23, 19)).getDate()).toBe(24);
  });
  it('picks the coming Saturday and Monday', () => {
    const wed = new Date(2026, 11, 23, 10); // Wednesday
    expect(pick('weekend', wed).getDay()).toBe(6);
    expect(pick('weekend', wed).getDate()).toBe(26);
    expect(pick('nextweek', wed).getDay()).toBe(1);
    expect(pick('nextweek', wed).getDate()).toBe(28);
    const sun = pick('weekend', new Date(2026, 11, 27, 10)); // a Sunday goes to the next Saturday
    expect([sun.getMonth(), sun.getDate()]).toEqual([0, 2]);
  });
  it('always lands in the future', () => {
    const now = new Date(2026, 11, 26, 23, 59);
    for (const s of SHORTCUTS) expect(s.at(now).getTime()).toBeGreaterThan(now.getTime());
  });
  it('reads a saved list in order, drops unknown ids and falls back when empty', () => {
    expect(toValue(chosen('weekend,nope,in3h,weekend'))).toBe('weekend,in3h');
    expect(toValue(chosen(''))).toBe('in1h,evening,tomorrow,weekend');
    expect(toValue(chosen(null))).toBe('in1h,evening,tomorrow,weekend');
  });
});
