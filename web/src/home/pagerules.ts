// Time-of-day Home pages (IDEA-022). A layout may carry rules that choose which of the person's own pages
// opens first, by weekday, time of day or the kind of day it is. They only choose a page: they never move a
// tile, the person can always switch page by hand, and they are applied only on launch and on return to Home.
import type { HomePageRule, HomePageRules } from '../api/client';
import type { Layout } from './grid';
import { MAX_PAGE_NAMES } from './pages';

export const MAX_RULES = 20;
export const DAYS: { id: NonNullable<HomePageRule['days']>[number]; label: string }[] = [
  { id: 'mon', label: 'Mon' }, { id: 'tue', label: 'Tue' }, { id: 'wed', label: 'Wed' }, { id: 'thu', label: 'Thu' },
  { id: 'fri', label: 'Fri' }, { id: 'sat', label: 'Sat' }, { id: 'sun', label: 'Sun' },
];
const BY_JS_DAY = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];

const minutes = (t: string): number => {
  const [h, m] = t.split(':').map(Number);
  return h * 60 + m;
};

/** Whether one rule holds at a moment on the person's own clock, on a day of the given kind (if known). */
export function ruleHolds(r: HomePageRule, now: Date, kind?: string): boolean {
  if (r.days?.length && !r.days.includes(BY_JS_DAY[now.getDay()] as never)) return false;
  if (r.from && r.to) {
    const at = now.getHours() * 60 + now.getMinutes();
    const a = minutes(r.from);
    const b = minutes(r.to);
    // A window that ends before it starts runs past midnight; it is judged by the day it is now.
    const inside = a === b ? true : a < b ? at >= a && at < b : at >= a || at < b;
    if (!inside) return false;
  }
  if (r.kind && r.kind !== kind) return false;
  return true;
}

/** The page the rules choose now, or null when they are off or none holds. Only pages that exist count. */
export function pickPage(rules: HomePageRules | undefined, now: Date, kind: string | undefined, pages: number): number | null {
  if (!rules || rules.mode === 'off') return null;
  for (const r of rules.rules) {
    if (r.page < pages && ruleHolds(r, now, kind)) return r.page;
  }
  return null;
}

/** Whether any rule needs to know the kind of day, so the day is only asked for when it matters. */
export const usesKind = (rules: HomePageRules | undefined): boolean => !!rules && rules.mode !== 'off' && rules.rules.some((r) => !!r.kind);

/** The person's local date as YYYY-MM-DD. */
export function localDate(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** A new rule for a page: every day, all day, until the person narrows it. Shows as needing a condition. */
export const newRule = (page = 0): HomePageRule => ({ page, days: ['mon', 'tue', 'wed', 'thu', 'fri'], from: '06:00', to: '09:00' });

/** The layout with its rules replaced; off with no rules removes them from the layout. */
export function withRules(l: Layout, rules: HomePageRules | undefined): Layout {
  const { pageRules: _old, ...rest } = l;
  void _old;
  if (!rules || (rules.mode === 'off' && rules.rules.length === 0)) return rest;
  return { ...rest, pageRules: { mode: rules.mode, rules: rules.rules.slice(0, MAX_RULES).map((r) => ({ ...r, page: Math.min(Math.max(r.page, 0), MAX_PAGE_NAMES - 1) })) } };
}

/** A rule as words, such as "Mon, Tue 06:30 to 08:30". */
export function describeRule(r: HomePageRule, kindName?: string): string {
  const parts: string[] = [];
  if (r.days?.length) parts.push(DAYS.filter((d) => r.days!.includes(d.id)).map((d) => d.label).join(', '));
  if (r.from && r.to) parts.push(`${r.from} to ${r.to}`);
  if (r.kind) parts.push(kindName ?? 'a kind of day');
  return parts.join(', ') || 'Needs a day, a time or a kind of day';
}

/** Whether a rule has something to hold on; the server refuses one that does not. */
export const ruleIsComplete = (r: HomePageRule): boolean => !!(r.days?.length || (r.from && r.to) || r.kind);
