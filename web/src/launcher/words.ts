// Plain words for the Screen time screens. The server checks every save and
// decides every answer; these only say things plainly and keep drafts tidy.
import type { LauncherAppRule, LauncherPolicy } from '../api/client';
import { daysWords, hhmm } from '../timelines/words';

/** What each level can really do, said without overselling it (spec 06AZ). */
export const levels: { id: string; label: string; says: string }[] = [
  { id: 'hide', label: 'Hide shortcuts', says: 'FamLogic hides closed apps. A child can still open one another way.' },
  { id: 'launch', label: 'Block launches through FamLogic', says: 'Closed apps will not open from FamLogic. They can still open from elsewhere on the phone.' },
  { id: 'device', label: 'Held by the phone', says: 'The phone itself stops closed apps. This needs the device set up for it.' },
];
export const levelSays = (id: string) => levels.find((l) => l.id === id)?.says ?? '';

export const modes = [
  { id: 'standard', label: 'Standard' },
  { id: 'easy', label: 'Easy Viewing' },
  { id: 'car', label: 'Car' },
];

export const accessWords: Record<string, string> = {
  allowed: 'Allowed',
  blocked: 'Blocked',
  approval: 'Needs a guardian to approve',
};

export function conditionWords(r: LauncherAppRule): string {
  const items = r.conditions?.items ?? [];
  if (items.length === 0) return '';
  const part = (c: (typeof items)[number]) =>
    c.kind === 'timeline_block' ? (c.label ? `it is the ${c.label} part of the day` : 'it is inside a block of the day') :
    c.kind === 'wake' ? `the Wake Up Clock says ${c.state === 'up' ? 'time to get up' : c.state === 'nearly' ? 'nearly time' : 'stay in bed'}` :
    `${c.respId ? 'that ' : 'every '}${c.respKind ?? 'job'} due today is done`;
  return 'Opens when ' + items.map(part).join(r.conditions?.mode === 'any' ? ', or when ' : ', and when ');
}

/** Where a grown-up can put an app on the device. Empty is the usual place, the app list. */
export const placeWords: Record<string, string> = {
  '': 'In the app list',
  home: 'On Home',
  hidden: 'Hidden from the list',
};

export function ruleWords(r: LauncherAppRule): string {
  const bits = [accessWords[r.access] ?? r.access];
  if (r.place === 'home') bits.push('on Home');
  if (r.place === 'hidden') bits.push('hidden from the list');
  if (r.dailyMinutes) bits.push(`${r.dailyMinutes} minutes a day`);
  if (r.windows && r.windows.length > 0) bits.push('only ' + r.windows.map((x) => `${daysWords(x.days).toLowerCase()} ${hhmm(x.start)} to ${hhmm(x.end)}`).join(' and '));
  const c = conditionWords(r);
  if (c) bits.push(c);
  return bits.join(', ');
}

export const emptyPolicy = (): LauncherPolicy => ({
  default: 'allowed',
  essentials: [],
  apps: [],
  bedtime: { enabled: false, start: 21 * 60, end: 7 * 60, windDownMinutes: 30 },
  school: { enabled: false, days: [0, 1, 2, 3, 4], start: 8 * 60 + 30, end: 15 * 60, allowApps: [] },
  dailyMinutes: 0,
});

/** A copy safe to edit, with every list present. */
export function draftOf(p: LauncherPolicy): LauncherPolicy {
  const c = JSON.parse(JSON.stringify(p)) as LauncherPolicy;
  c.essentials ??= [];
  c.apps ??= [];
  c.school.allowApps ??= [];
  c.dailyMinutes ??= 0;
  return c;
}

/** Drop blank rows and numbers of zero before saving. */
export function tidy(p: LauncherPolicy): LauncherPolicy {
  const c = draftOf(p);
  c.apps = c.apps.filter((a) => a.app.trim() !== '').map((a) => ({ ...a, app: a.app.trim(), label: a.label?.trim() || undefined, place: a.place === 'home' || a.place === 'hidden' ? a.place : undefined, dailyMinutes: a.dailyMinutes || undefined, windows: a.windows?.length ? a.windows : undefined, conditions: a.conditions && a.conditions.items.length > 0 ? a.conditions : undefined }));
  c.essentials = (c.essentials ?? []).map((x) => x.trim()).filter(Boolean);
  c.school.allowApps = (c.school.allowApps ?? []).map((x) => x.trim()).filter(Boolean);
  return c;
}

/** Split a comma or line separated list of app names. */
export const listOf = (text: string): string[] => text.split(/[\n,]/).map((x) => x.trim()).filter(Boolean);

export function requestWords(r: { kind: string; label?: string; app?: string; minutes?: number }): string {
  return r.kind === 'time' ? `more time${r.minutes ? `: ${r.minutes} minutes` : ''}` : `to open ${r.label || r.app || 'an app'}`;
}

// What a car screen may keep open while the car is moving. Calls and Safety are
// always open; Maintenance, Fuel and the driver card open only when parked.
export const carFunctions = [
  { id: 'navigation', label: 'Navigation' },
  { id: 'calls', label: 'Calls' },
  { id: 'media', label: 'Media controls' },
  { id: 'safety', label: 'Safety' },
  { id: 'rides', label: 'Rides' },
  { id: 'settings', label: 'Settings' },
];
export const carAlwaysOpen = ['calls', 'safety'];
export const carWords = 'Calls and Safety stay open while driving. Maintenance, fuel and the driver card open only when parked. Nobody can change that on the car screen itself.';
export const carAccountWords = 'The parked screens show what the account signed in on the car screen may see, not what the driver may see. Sign the car screen in with an account that sees only what everyone in the car may see. (Proposed)';
