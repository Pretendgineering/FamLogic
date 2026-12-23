// Helpers for Feed Memories: the person's own today, and how long ago a post was.

/** Today as year-month-day in the person's own time zone. */
export function today(now: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`;
}

/** "1 year ago" or "3 years ago", from the post's year to the year of the given today. */
export function yearsAgo(posted: string, date: string): string {
  const n = Math.max(1, Number(date.slice(0, 4)) - new Date(posted).getFullYear());
  return n === 1 ? '1 year ago' : `${n} years ago`;
}

/** The month-day of a date, as the server writes hidden days. */
export const monthDay = (date: string) => date.slice(5);
