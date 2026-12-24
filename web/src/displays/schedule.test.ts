import { describe, expect, it } from 'vitest';
import fixtureFile from '../../../contracts/fixtures/display-schedule.json';
import { isNight, pageAt, schemeNow, type Rule } from './schedule';

type Case = { about: string; zone: string; at: string; page: string; night: boolean; noNight?: boolean };
const f = fixtureFile as unknown as { pages: string[]; schedule: Rule[]; night: { start: number; end: number }; cases: Case[] };

describe('shared display schedule cases', () => {
  for (const c of f.cases) {
    it(c.about, () => {
      const at = new Date(c.at);
      expect(pageAt(f.pages.map((id) => ({ id })), f.schedule, at, c.zone)?.id).toBe(c.page);
      const d = c.noNight ? { nightStart: -1, nightEnd: -1 } : { nightStart: f.night.start, nightEnd: f.night.end };
      expect(isNight(d, at, c.zone)).toBe(c.night);
    });
  }
});

describe('light or dark on a screen', () => {
  const at = (h: number) => new Date(Date.UTC(2026, 11, 24, h, 0, 0));
  it('keeps the screen own look when the profile says nothing', () => {
    expect(schemeNow(undefined, at(12), 'UTC')).toBe('');
  });
  it('can be always light or always dark', () => {
    expect(schemeNow({ scheme: 'light' }, at(23), 'UTC')).toBe('light');
    expect(schemeNow({ scheme: 'dark' }, at(12), 'UTC')).toBe('dark');
  });
  it('is light by day and dark outside the hours', () => {
    const a = { scheme: 'day', lightFrom: 7 * 60, lightUntil: 19 * 60 };
    expect(schemeNow(a, at(9), 'UTC')).toBe('light');
    expect(schemeNow(a, at(19), 'UTC')).toBe('dark');
    expect(schemeNow(a, at(3), 'UTC')).toBe('dark');
  });
});
