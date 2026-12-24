// Which page a screen shows and when night mode applies. The same rules run on
// the server (displays.PageAt, IsNight) and against the same shared cases, so a
// screen that has lost contact still follows the household's schedule.
export type Rule = { days: number[]; start: number; end: number; pageId: string };
export type Dimming = { nightStart: number; nightEnd: number };

/** Weekday (0 Monday to 6 Sunday) and minutes after midnight, in a time zone. */
export function localParts(at: Date, zone?: string): { day: number; minute: number } {
  const f = new Intl.DateTimeFormat('en-GB', { timeZone: zone, weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
  const parts = Object.fromEntries(f.formatToParts(at).map((p) => [p.type, p.value]));
  const day = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].indexOf(parts.weekday);
  return { day, minute: Number(parts.hour) * 60 + Number(parts.minute) };
}

const within = (m: number, start: number, end: number) => (start < end ? m >= start && m < end : m >= start || m < end);

/** The first matching rule's page, otherwise the first page. */
export function pageAt<P extends { id: string }>(pages: P[], schedule: Rule[], at: Date, zone?: string): P | undefined {
  const { day, minute } = localParts(at, zone);
  for (const r of schedule) {
    if (r.days.includes(day) && within(minute, r.start, r.end)) {
      const p = pages.find((x) => x.id === r.pageId);
      if (p) return p;
    }
  }
  return pages[0];
}

export function isNight(d: Dimming, at: Date, zone?: string): boolean {
  if (d.nightStart === -1 && d.nightEnd === -1) return false;
  return within(localParts(at, zone).minute, d.nightStart, d.nightEnd);
}

/** The index of the page a time rule pins now, or -1 when none does. */
export function pinnedIndex(pages: { id: string }[], schedule: Rule[], at: Date, zone?: string): number {
  const { day, minute } = localParts(at, zone);
  for (const r of schedule) {
    if (r.days.includes(day) && within(minute, r.start, r.end)) {
      const i = pages.findIndex((x) => x.id === r.pageId);
      if (i >= 0) return i;
    }
  }
  return -1;
}

export type Appearance = { scheme: string; lightFrom?: number; lightUntil?: number };

/** Light or dark on a screen now: the profile's choice, with "day" light between its two times and dark outside them. Empty when the profile leaves it to the screen. */
export function schemeNow(a: Appearance | undefined, at: Date, zone?: string): 'light' | 'dark' | '' {
  if (!a) return '';
  if (a.scheme === 'light' || a.scheme === 'dark') return a.scheme;
  if (a.scheme !== 'day' || a.lightFrom === undefined || a.lightUntil === undefined) return '';
  return within(localParts(at, zone).minute, a.lightFrom, a.lightUntil) ? 'light' : 'dark';
}
