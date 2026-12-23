// Advice about clashes (06Q, IDEA-085), worded for the calendar. Hints are
// advice: they never block or change anything.
import type { CalendarHint } from '../api/client';

const legWord = (l?: string) => (l === 'pickup' ? 'pickup' : 'drop-off');

/** One plain sentence for a hint; `nameOf` turns a membership id into a name and `me` into "You". */
export function hintText(h: CalendarHint, nameOf: (id: string) => string, me: string): string {
  const who = h.member ? (h.member === me ? 'You' : nameOf(h.member)) : 'Someone';
  switch (h.kind) {
    case 'ride_open':
      return `${h.title}: nobody is driving the ${legWord(h.leg)} yet`;
    case 'ride_asked':
      return `${h.title}: ${who === 'You' ? 'you have' : `${who} has`} been asked to drive the ${legWord(h.leg)} and ${who === 'You' ? 'have' : 'has'} not answered`;
    case 'driver_clash':
      return `${h.title}: ${who} ${who === 'You' ? 'are' : 'is'} driving the ${legWord(h.leg)} close to a drive for ${h.other ?? 'another event'}`;
    case 'driver_busy':
      return `${h.title}: ${who} ${who === 'You' ? 'are' : 'is'} driving the ${legWord(h.leg)} while ${who === 'You' ? 'you are' : 'they are'} at ${h.other ?? 'another event'}`;
    case 'routine_clash':
      return `${h.title}: ${h.other ?? 'a routine'} is due while ${who === 'You' ? 'you are' : `${who} is`} there`;
    default:
      return h.title;
  }
}

/** Hints that fall on a day (YYYY-MM-DD, local), in time order. */
export const hintsOn = (hints: CalendarHint[], day: string): CalendarHint[] =>
  hints.filter((h) => {
    const d = new Date(h.start);
    const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    return key === day;
  });
