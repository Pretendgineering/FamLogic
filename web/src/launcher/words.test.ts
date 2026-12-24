import { describe, expect, it } from 'vitest';
import { conditionWords, draftOf, emptyPolicy, listOf, requestWords, ruleWords, tidy } from './words';

describe('screen time words', () => {
  it('says conditions plainly', () => {
    expect(conditionWords({ app: 'games', access: 'allowed', conditions: { mode: 'all', items: [{ kind: 'responsibility', respKind: 'routine' }, { kind: 'wake', state: 'up' }] } })).toBe(
      'Opens when every routine due today is done, and when the Wake Up Clock says time to get up',
    );
    expect(conditionWords({ app: 'games', access: 'allowed' })).toBe('');
  });
  it('summarises a rule', () => {
    expect(ruleWords({ app: 'games', access: 'approval', dailyMinutes: 30 })).toBe('Needs a guardian to approve, 30 minutes a day');
    expect(ruleWords({ app: 'reader', access: 'allowed', place: 'home' })).toBe('Allowed, on Home');
    expect(ruleWords({ app: 'games', access: 'blocked', place: 'hidden' })).toBe('Blocked, hidden from the list');
    expect(tidy({ ...emptyPolicy(), apps: [{ app: 'a', access: 'allowed', place: 'drawer' }, { app: 'b', access: 'allowed', place: 'home' }] }).apps.map((x) => x.place)).toEqual([undefined, 'home']);
  });
  it('says set times', () => {
    expect(ruleWords({ app: 'games', access: 'allowed', windows: [{ days: [0, 1, 2, 3, 4], start: 960, end: 1140 }] })).toBe('Allowed, only weekdays 16:00 to 19:00');
  });
  it('tidies a draft before saving', () => {
    const p = draftOf(emptyPolicy());
    p.apps.push({ app: '  ', access: 'allowed' }, { app: ' games ', label: ' ', access: 'blocked', dailyMinutes: 0, conditions: { mode: 'all', items: [] } });
    const t = tidy(p);
    expect(t.apps).toEqual([{ app: 'games', label: undefined, access: 'blocked', dailyMinutes: undefined, windows: undefined, conditions: undefined }]);
  });
  it('reads app lists and requests', () => {
    expect(listOf('a, b\n c ,')).toEqual(['a', 'b', 'c']);
    expect(requestWords({ kind: 'time', minutes: 15 })).toBe('more time: 15 minutes');
    expect(requestWords({ kind: 'app', label: 'Drawing' })).toBe('to open Drawing');
  });
});
