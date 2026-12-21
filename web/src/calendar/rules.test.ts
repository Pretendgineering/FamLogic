import { describe, expect, it } from 'vitest';
import { fromInput, plusHour, repeatIdOf, ruleOf, toInput } from './rules';

describe('event editor helpers', () => {
  it('maps repeat choices to rules and back', () => {
    expect(ruleOf('weekly')).toBe('FREQ=WEEKLY');
    expect(ruleOf('none')).toBe('');
    expect(repeatIdOf('FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR')).toBe('weekdays');
    expect(repeatIdOf('FREQ=MONTHLY;BYDAY=2SA')).toBe('custom');
    expect(ruleOf('custom', 'FREQ=MONTHLY;BYDAY=2SA')).toBe('FREQ=MONTHLY;BYDAY=2SA');
  });
  it('keeps wall-clock times as typed', () => {
    expect(toInput('2026-12-25T09:00:00', false)).toBe('2026-12-25T09:00');
    expect(toInput('2026-12-25', true)).toBe('2026-12-25');
    expect(fromInput('2026-12-25T09:00', false)).toBe('2026-12-25T09:00:00');
    expect(fromInput('', false)).toBe('');
  });
  it('defaults the end an hour after the start across midnight', () => {
    expect(plusHour('2026-12-25T23:30', false)).toBe('2026-12-26T00:30');
    expect(plusHour('2026-12-25', true)).toBe('2026-12-25');
  });
});
