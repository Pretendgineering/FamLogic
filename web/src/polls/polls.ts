// What the poll control shows, kept apart so it can be tested.
import type { Poll } from '../api/client';

/** The share of voters who chose an option, as a whole percent (0 when nobody has voted). */
export function percent(votes: number | undefined, voters: number | undefined): number {
  if (!votes || !voters) return 0;
  return Math.round((votes / voters) * 100);
}

/** The choices after tapping one option: a single-choice poll holds one, a multiple-choice poll toggles it. */
export function nextChoices(poll: Pick<Poll, 'multiple'>, current: string[], id: string): string[] {
  if (!poll.multiple) return current.length === 1 && current[0] === id ? [] : [id];
  return current.includes(id) ? current.filter((c) => c !== id) : [...current, id];
}

/** One plain line about when the poll ends or ended. */
export function whenText(poll: Pick<Poll, 'closed' | 'closedAt' | 'closes'>, now: Date = new Date()): string {
  const day = (iso: string) => new Date(iso).toLocaleString([], { weekday: 'short', day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
  if (poll.closed) return poll.closedAt ? `Closed ${day(poll.closedAt)}` : 'Closed';
  if (poll.closes && new Date(poll.closes) > now) return `Closes ${day(poll.closes)}`;
  return 'Open until its maker closes it';
}

/** What to say about results the reader cannot see yet. */
export function hiddenText(poll: Pick<Poll, 'results' | 'resultsVisible' | 'closed'>): string {
  if (poll.resultsVisible) return '';
  return poll.results === 'after_close' ? 'Results show when the poll closes.' : 'Results show after you vote.';
}

/** A line under the options: how many people voted and whether it is anonymous. */
export function votersText(poll: Pick<Poll, 'voterCount' | 'anonymous'>): string {
  const n = poll.voterCount;
  const anon = poll.anonymous ? ' Votes are anonymous.' : '';
  if (n === undefined) return poll.anonymous ? 'Votes are anonymous.' : '';
  return `${n === 1 ? '1 person has' : `${n} people have`} voted.${anon}`;
}
