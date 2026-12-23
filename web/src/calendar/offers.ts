import type { ChecklistTemplateLink } from '../api/client';

/** What an event is, as the template offers ask for it: its series, its calendar and its category. */
export function offerMatches(e: { uid: string; calendarId: string; category?: string }): ChecklistTemplateLink[] {
  const out: ChecklistTemplateLink[] = [];
  if (e.uid) out.push({ kind: 'event_series', value: e.uid });
  if (e.calendarId) out.push({ kind: 'event_calendar', value: e.calendarId });
  if (e.category && e.category.trim()) out.push({ kind: 'event_category', value: e.category.trim() });
  return out;
}

/** "5 things" for a list, in plain words. */
export const itemsText = (n: number): string => `${n} ${n === 1 ? 'thing' : 'things'}`;
