import { describe, expect, it } from 'vitest';
import fixtureFile from '../../../contracts/fixtures/display-schedule.json';
import { isNight, pageAt, type Rule } from './schedule';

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
