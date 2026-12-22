// Guest links look like https://server/#/guest/<secret>. The secret sits in the
// hash so it is never sent in a page request or kept in server logs.
const PREFIX = '#/guest/';

export function parseGuestToken(hash: string): string | null {
  if (!hash.startsWith(PREFIX)) return null;
  const t = decodeURIComponent(hash.slice(PREFIX.length)).trim();
  return t === '' ? null : t;
}

/** The full address of a guest's page, from the path the server gave once. */
export function guestUrl(path: string, origin: string): string {
  return origin + path;
}

/**
 * When the event is, in words, in the event's own time zone so every guest
 * reads the same hour. An all-day event gives dates only.
 */
export function whenText(start: string, end: string, zone: string, allDay: boolean, locale?: string): string {
  const s = new Date(start);
  const e = new Date(end);
  const day = new Intl.DateTimeFormat(locale, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: zone });
  const time = new Intl.DateTimeFormat(locale, { hour: 'numeric', minute: '2-digit', timeZone: zone });
  if (allDay) {
    // The server sends midnight in the event's zone; the end is the day after the last day, so half a day back is always inside the last day.
    const last = new Date(e.getTime() - 12 * 3600 * 1000);
    const one = day.format(last) === day.format(s);
    return one ? day.format(s) : `${day.format(s)} to ${day.format(last)}`;
  }
  const sameDay = day.format(s) === day.format(e);
  if (e.getTime() === s.getTime()) return `${day.format(s)}, ${time.format(s)}`;
  return sameDay ? `${day.format(s)}, ${time.format(s)} to ${time.format(e)}` : `${day.format(s)}, ${time.format(s)} to ${day.format(e)}, ${time.format(e)}`;
}
