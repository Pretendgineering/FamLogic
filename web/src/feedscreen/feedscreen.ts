// What the Family Feed screen shows for a post, kept apart so it can be tested.
import type { FeedPost } from '../api/client';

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
