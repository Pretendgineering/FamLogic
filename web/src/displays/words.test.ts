import { describe, expect, it } from 'vitest';
import { moduleWords, parseSize, placeable, ruleWords } from './words';

const hhmm = (m: number) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;

describe('display words', () => {
  it('never offers personal or server tiles for a shared screen', () => {
    expect(placeable({ id: 'tasks.mine', module: 'tasks' })).toBe(false);
    expect(placeable({ id: 'server.health', module: 'server' })).toBe(false);
    expect(placeable({ id: 'clock' })).toBe(true);
    expect(placeable({ id: 'board', module: 'board' })).toBe(true);
  });
  it('says what a screen may show in plain words', () => {
    expect(moduleWords([])).toBe('Nothing but the clock');
    expect(moduleWords(['calendar', 'meals'])).toBe('Calendar, Meal plan');
  });
  it('says when a rule runs into the next day', () => {
    expect(ruleWords([0, 1, 2, 3, 4], 17 * 60, 6 * 60, hhmm)).toBe('Weekdays, 17:00 to 06:00 (into the next day)');
    expect(ruleWords([5, 6], 8 * 60, 10 * 60, hhmm)).toBe('Weekends, 08:00 to 10:00');
  });
  it('reads sizes', () => {
    expect(parseSize('4x2')).toEqual({ w: 4, h: 2 });
  });
});
