import { describe, expect, it } from 'vitest';
import { hiddenText, nextChoices, percent, sentText, votersText, whenText, winnerOf } from './polls';

describe('poll helpers', () => {
  it('rounds the share of voters and never divides by zero', () => {
    expect(percent(1, 3)).toBe(33);
    expect(percent(2, 3)).toBe(67);
    expect(percent(0, 0)).toBe(0);
    expect(percent(undefined, undefined)).toBe(0);
  });
  it('single choice holds one option and tapping it again takes the vote back', () => {
    expect(nextChoices({ multiple: false }, [], 'a')).toEqual(['a']);
    expect(nextChoices({ multiple: false }, ['a'], 'b')).toEqual(['b']);
    expect(nextChoices({ multiple: false }, ['a'], 'a')).toEqual([]);
  });
  it('multiple choice toggles', () => {
    expect(nextChoices({ multiple: true }, ['a'], 'b')).toEqual(['a', 'b']);
    expect(nextChoices({ multiple: true }, ['a', 'b'], 'a')).toEqual(['b']);
  });
  it('says when it ends in plain words', () => {
    const now = new Date('2026-12-22T12:00:00Z');
    expect(whenText({ closed: false }, now)).toBe('Open until its maker closes it');
    expect(whenText({ closed: false, closes: '2026-12-25T18:00:00Z' }, now)).toMatch(/^Closes /);
    expect(whenText({ closed: true, closedAt: '2026-12-22T11:00:00Z' }, now)).toMatch(/^Closed /);
    expect(whenText({ closed: true }, now)).toBe('Closed');
  });
  it('explains hidden results by the poll setting', () => {
    expect(hiddenText({ results: 'after_vote', resultsVisible: false, closed: false })).toBe('Results show after you vote.');
    expect(hiddenText({ results: 'after_close', resultsVisible: false, closed: false })).toBe('Results show when the poll closes.');
    expect(hiddenText({ results: 'always', resultsVisible: true, closed: false })).toBe('');
  });
  it('counts voters and says so for an anonymous poll', () => {
    expect(votersText({ voterCount: 1, anonymous: false })).toBe('1 person has voted.');
    expect(votersText({ voterCount: 3, anonymous: true })).toBe('3 people have voted. Votes are anonymous.');
    expect(votersText({ anonymous: true })).toBe('Votes are anonymous.');
    expect(votersText({ anonymous: false })).toBe('');
  });
  it('names the winner only when there is one', () => {
    const o = (id: string, votes: number) => ({ id, text: id, addedBy: 'm', votes });
    expect(winnerOf({ resultsVisible: true, options: [o('a', 2), o('b', 1)] })).toBe('a');
    expect(winnerOf({ resultsVisible: true, options: [o('a', 1), o('b', 1)] })).toBeNull();
    expect(winnerOf({ resultsVisible: true, options: [o('a', 0), o('b', 0)] })).toBeNull();
    expect(winnerOf({ resultsVisible: false, options: [o('a', 5)] })).toBeNull();
  });
  it('says where a result went', () => {
    expect(sentText([])).toBe('');
    expect(sentText(['meal'])).toBe('Sent to the meal plan.');
    expect(sentText(['meal', 'calendar'])).toBe('Sent to the meal plan and the calendar.');
  });
});
