import { describe, expect, it } from 'vitest';
import { fromInput, plusHour, reminderLabel, repeatIdOf, ruleOf, toggleReminder, toInput } from './rules';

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

describe('reminders', () => {
  it('keeps the list sorted and without repeats', () => {
    expect(toggleReminder([60], 15, true)).toEqual([15, 60]);
    expect(toggleReminder([15, 60], 15, true)).toEqual([15, 60]);
    expect(toggleReminder([15, 60], 60, false)).toEqual([15]);
  });
  it('names a stored reminder that is not a preset in words', () => {
    expect(reminderLabel(15)).toBe('15 minutes before');
    expect(reminderLabel(2880)).toBe('2 days before');
    expect(reminderLabel(120)).toBe('2 hours before');
    expect(reminderLabel(7)).toBe('7 minutes before');
  });
});
