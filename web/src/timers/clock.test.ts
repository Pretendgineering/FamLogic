import { describe, expect, it } from 'vitest';
import { actionsFor, clock, elapsed, secsLeft, stopwatchClock, used } from './clock';

describe('timer clock', () => {
  it('writes a time', () => {
    expect(clock(65)).toBe('1:05');
    expect(clock(3725)).toBe('1:02:05');
    expect(clock(-3)).toBe('0:00');
    expect(stopwatchClock(75430)).toBe('1:15.43');
  });
  it('counts down to the end instant, not from a local start', () => {
    const t = { state: 'running' as const, endsAt: '2026-12-22T10:10:00Z', remainingSecs: 0 };
    expect(secsLeft(t, Date.parse('2026-12-22T10:09:30Z'))).toBe(30);
    expect(secsLeft(t, Date.parse('2026-12-22T10:11:00Z'))).toBe(0);
    expect(secsLeft({ state: 'paused', remainingSecs: 90 }, 0)).toBe(90);
    expect(secsLeft({ state: 'done', remainingSecs: 90 }, 0)).toBe(0);
  });
  it('runs a stopwatch from its start and the time before it', () => {
    expect(elapsed({ state: 'running', startedAt: '2026-12-22T10:00:00Z', elapsedMs: 5000 }, Date.parse('2026-12-22T10:00:10Z'))).toBe(15000);
    expect(elapsed({ state: 'paused', elapsedMs: 5000 }, 0)).toBe(5000);
  });
  it('measures how much is used', () => {
    expect(used({ durationSecs: 100, state: 'paused', remainingSecs: 25 }, 0)).toBe(0.75);
    expect(used({ durationSecs: 0, state: 'idle', remainingSecs: 0 }, 0)).toBe(0);
  });
  it('offers the buttons that fit', () => {
    expect(actionsFor({ state: 'running', kind: 'timer' })).toEqual(['pause', 'reset', 'cancel']);
    expect(actionsFor({ state: 'cancelled', kind: 'timer' })).toEqual([]);
  });
});
