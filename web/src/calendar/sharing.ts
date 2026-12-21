// Calendar sharing as the screen shows it (spec 03F, 03G): one choice for
// everyone and, optionally, a different choice for each person. A person's own
// choice replaces the one for everyone; "Same as everyone" means they have none.
import type { CalendarShareRule } from '../api/client';

export type Level = 'view' | 'contribute' | 'edit' | 'manage';
/** What one row can hold. "custom" is a rule this screen keeps as it is. */
export type Choice = 'inherit' | 'none' | Level | 'custom';

export const levels: { id: Level; label: string; help: string }[] = [
  { id: 'view', label: 'View', help: 'Can see events.' },
  { id: 'contribute', label: 'Contribute', help: 'Can also add events.' },
  { id: 'edit', label: 'Edit', help: 'Can also change and remove any event.' },
  { id: 'manage', label: 'Manage', help: 'Can also rename the calendar, change who it is shared with and delete it.' },
];

export interface Draft {
  everyone: Choice; // 'none' here means the calendar is not shared with everyone
  people: Record<string, Choice>;
}

const asChoice = (r: CalendarShareRule): Choice => (r.noAccess ? 'none' : r.custom ? 'custom' : ((r.level as Level | undefined) ?? 'view'));

export function draftOf(rules: CalendarShareRule[]): { draft: Draft; custom: Record<string, CalendarShareRule> } {
  const draft: Draft = { everyone: 'none', people: {} };
  const custom: Record<string, CalendarShareRule> = {};
  for (const r of rules) {
    if (r.custom) custom[r.member] = r;
    if (r.member === '*') draft.everyone = asChoice(r);
    else draft.people[r.member] = asChoice(r);
  }
  return { draft, custom };
}

export function rulesOf(draft: Draft, custom: Record<string, CalendarShareRule> = {}): CalendarShareRule[] {
  const out: CalendarShareRule[] = [];
  const one = (member: string, c: Choice) => {
    if (c === 'inherit') return;
    if (c === 'custom') {
      if (custom[member]) out.push(custom[member]);
    } else if (c === 'none') {
      if (member !== '*') out.push({ member, noAccess: true });
    } else out.push({ member, level: c });
  };
  one('*', draft.everyone);
  for (const [m, c] of Object.entries(draft.people)) one(m, c);
  return out;
}

/** A sentence about what a person ends up with, for the preview under each row. */
export function effectiveText(draft: Draft, member: string): string {
  const own = draft.people[member] ?? 'inherit';
  const c = own === 'inherit' ? draft.everyone : own;
  if (c === 'none') return 'No access';
  if (c === 'custom') return 'Custom permissions';
  return levels.find((l) => l.id === c)?.label ?? 'No access';
}
