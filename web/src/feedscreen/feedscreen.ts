// What the Family Feed screen shows for a post, kept apart so it can be tested.
import type { FeedActivity, FeedPost } from '../api/client';

/** The day heading a post sits under, such as "Tuesday, 22 December". */
export function dayHeading(iso: string, now: Date = new Date()): string {
  const d = new Date(iso);
  const sameDay = (a: Date, b: Date) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  if (sameDay(d, now)) return 'Today';
  const y = new Date(now);
  y.setDate(y.getDate() - 1);
  if (sameDay(d, y)) return 'Yesterday';
  return d.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' });
}

/** Posts grouped under day headings, in the order given. Pinned posts sit first, under their own heading. */
export function grouped(posts: FeedPost[], now: Date = new Date()): { heading: string; posts: FeedPost[] }[] {
  const out: { heading: string; posts: FeedPost[] }[] = [];
  const add = (heading: string, p: FeedPost) => {
    const last = out[out.length - 1];
    if (last && last.heading === heading) last.posts.push(p);
    else out.push({ heading, posts: [p] });
  };
  for (const p of posts.filter((x) => x.pinned)) add('Pinned', p);
  for (const p of posts.filter((x) => !x.pinned)) add(dayHeading(p.posted, now), p);
  return out;
}

/** The oldest post's time, to ask for the page before it. */
export function pageBefore(posts: FeedPost[]): string | undefined {
  const times = posts.filter((p) => !p.pinned).map((p) => p.posted);
  return times.length ? times.reduce((a, b) => (a < b ? a : b)) : undefined;
}

/** What an activity entry says, in plain words. */
export function activityText(a: FeedActivity, who: string): string {
  const title = a.title.trim();
  switch (a.kind) {
    case 'event':
      return title ? `${who} added the event ${title}` : `${who} added an event`;
    case 'notice':
      return title ? `${who} put up a notice: ${title}` : `${who} put up a notice`;
    case 'task':
      return title ? `${who} finished the task ${title}` : `${who} finished a task`;
  }
}

/** Where an activity entry opens: the screen its source lives in. */
export function activityHref(a: FeedActivity): string {
  return a.kind === 'event' ? '#/calendar' : a.kind === 'notice' ? '#/board' : '#/tasks';
}

/** One row of the Combined view: a post or an activity entry. */
export type Row = { at: string; pinned: boolean; post?: FeedPost; activity?: FeedActivity };

/** Posts and activity together, pinned posts first, then newest first, grouped under day headings. */
export function combined(posts: FeedPost[], activity: FeedActivity[], now: Date = new Date()): { heading: string; rows: Row[] }[] {
  const rows: Row[] = [
    ...posts.map((p) => ({ at: p.posted, pinned: p.pinned, post: p })),
    ...activity.map((a) => ({ at: a.at, pinned: false, activity: a })),
  ];
  const pinned = rows.filter((r) => r.pinned);
  const rest = rows.filter((r) => !r.pinned).sort((a, b) => (a.at < b.at ? 1 : a.at > b.at ? -1 : 0));
  const out: { heading: string; rows: Row[] }[] = [];
  const add = (heading: string, r: Row) => {
    const last = out[out.length - 1];
    if (last && last.heading === heading) last.rows.push(r);
    else out.push({ heading, rows: [r] });
  };
  for (const r of pinned) add('Pinned', r);
  for (const r of rest) add(dayHeading(r.at, now), r);
  return out;
}
