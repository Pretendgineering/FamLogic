import { describe, expect, it } from 'vitest';
import { rideFor, rideText, ridePrompts } from './rides';

const r = (o: Partial<{ leg: 'dropoff' | 'pickup'; occurrence: string; driver: string; asked: string }>) => ({ eventId: 'e', occurrence: '', leg: 'pickup' as const, driver: '', asked: '', askedBy: '', ...o });
const name = (id: string) => ({ a: 'Jules', b: 'Robin' })[id as 'a' | 'b'] ?? id;

describe('rides', () => {
  it('a date prefers its own ride, otherwise every-date', () => {
    const list = [r({ driver: 'a' }), r({ occurrence: '2026-12-28T16:00:00', driver: 'b' })];
    expect(rideFor(list, 'pickup', '2026-12-28T16:00:00')?.driver).toBe('b');
    expect(rideFor(list, 'pickup', '2026-12-29T16:00:00')?.driver).toBe('a');
    expect(rideFor(list, 'dropoff', null)).toBeUndefined();
  });
  it('words', () => {
    expect(rideText(undefined, name, 'a')).toBe('Nobody is driving yet');
    expect(rideText(r({ driver: 'a' }), name, 'a')).toBe('You are driving');
    expect(rideText(r({ driver: 'a' }), name, 'b')).toBe('Jules is driving');
    expect(rideText(r({ asked: 'a' }), name, 'a')).toBe('You have been asked to drive');
    expect(rideText(r({ asked: 'b' }), name, 'a')).toBe('Robin has been asked to drive');
    expect(rideText(r({ driver: 'a', asked: 'b' }), name, 'a')).toBe('You are driving; Robin has been asked to take over');
  });
  it('prompts', () => {
    expect(ridePrompts(undefined, 'a', false)).toEqual({ offer: true, ask: false, swap: false, answer: false, stepDown: false });
    expect(ridePrompts(r({ driver: 'a' }), 'a', true)).toEqual({ offer: false, ask: true, swap: true, answer: false, stepDown: true });
    expect(ridePrompts(r({ asked: 'a' }), 'a', false)).toEqual({ offer: false, ask: false, swap: false, answer: true, stepDown: false });
  });
});
