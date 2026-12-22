import { describe, expect, it } from 'vitest';
import type { Routine, RoutineRun } from '../api/client';
import { allowedSecs, clockWords, currentStep, duration, helpLine, progress, runNote, stepTime, usedFraction, whenLine } from './labels';

const step = (position: number, doneAt?: string) => ({ position, text: 's' + position, durationKind: 'none' as const, durationSecs: 0, extraSecs: 0, carried: false, missedBefore: false, doneAt });
const run = (o: Partial<RoutineRun> = {}): RoutineRun => ({ id: 'r', routineId: 'x', memberId: 'm', source: 'scheduled', title: 'Bedtime', startedAt: '', complete: false, steps: [step(0, 't'), step(1), step(2)], ...o });

describe('routine words', () => {
  it('counts progress and finds the current step', () => {
    expect(progress(run())).toEqual({ done: 1, total: 3 });
    expect(currentStep(run())?.position).toBe(1);
    expect(currentStep(run({ steps: [step(0, 't')] }))).toBeUndefined();
  });
  it('words a time', () => {
    expect(duration(120)).toBe('2 min');
    expect(duration(90)).toBe('1 min 30 sec');
    expect(duration(45)).toBe('45 sec');
    expect(duration(3600)).toBe('1 h');
    expect(stepTime({ durationKind: 'suggested', durationSecs: 120, extraSecs: 60 })).toBe('About 3 min');
    expect(stepTime({ durationKind: 'minimum', durationSecs: 60, extraSecs: 0 })).toBe('At least 1 min');
    expect(stepTime({ durationKind: 'none', durationSecs: 0, extraSecs: 0 })).toBe('');
  });
  it('says how a run ended without blame', () => {
    expect(runNote(run({ closedAt: 't', closeReason: 'scheduled_end' }))).toBe('Time was up, 2 steps left');
    expect(runNote(run({ closedAt: 't', closeReason: 'all_done', complete: true, steps: [step(0, 't')] }))).toBe('All done');
  });
  it('words a request and a schedule', () => {
    expect(helpLine({ id: 'h', runId: 'r', position: 1, memberId: 'm', kind: 'more_time', createdAt: '' }, 'Casey', 'Pajamas on')).toBe('Casey would like more time for Pajamas on');
    const r: Routine = { id: 'x', title: 'Bedtime', kind: 'routine', members: ['m'], start: '2026-12-20T19:00:00', zone: 'UTC', rule: 'FREQ=DAILY', endsAfterMin: 0, endWhenDone: true, carryover: false, guided: false, retired: false, steps: [] };
    expect(whenLine(r, new Map([['m', 'Casey']]))).toContain('Every day at');
    expect(whenLine({ ...r, start: '', rule: '' }, new Map([['m', 'Casey']]))).toBe('Started by hand for Casey');
    expect(whenLine({ ...r, kind: 'reference' }, new Map())).toBe('To read');
  });
});

describe('guided routine words', () => {
  const timed = (kind: 'none' | 'suggested' | 'minimum', secs: number, extra = 0) => ({ durationKind: kind, durationSecs: secs, extraSecs: extra });
  it('only timed steps have a clock and extra time adds on', () => {
    expect(allowedSecs(timed('none', 300))).toBe(0);
    expect(allowedSecs(timed('suggested', 120, 120))).toBe(240);
    expect(clockWords(0, 10)).toBe('');
    expect(clockWords(120, 30)).toBe('1 min 30 sec left');
    expect(clockWords(120, 120)).toContain('The time is up');
    expect(clockWords(120, 500)).toContain('ask for more time');
    expect(usedFraction(100, 25)).toBe(0.25);
    expect(usedFraction(100, 900)).toBe(1);
    expect(usedFraction(0, 5)).toBe(0);
  });
});
