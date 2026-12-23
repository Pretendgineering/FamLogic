// Plain words and small rules for the Family Display screens. The server
// checks every save; these only help the editor offer what will be accepted.
import { weekdayNames } from '../timelines/words';

/** Tile modules a shared screen can never show, and the personal tiles. Matches the server. */
export const neverOnScreen = new Set(['server', 'groups', 'vault', 'budget', 'health']);

export type Offered = { id: string; label: string; module?: string; sizes: string[] };

/** Can this tile be put on a shared screen at all? */
export function placeable(t: { id: string; module?: string }): boolean {
  return !t.id.endsWith('.mine') && !neverOnScreen.has(t.module ?? '');
}

/** What an unidentified viewer may be given, as words for the checklist. */
export const viewerModules: { id: string; label: string }[] = [
  { id: 'calendar', label: 'Calendar' },
  { id: 'meals', label: 'Meal plan' },
  { id: 'weather', label: 'Weather' },
  { id: 'timers', label: 'Timers' },
  { id: 'chores', label: 'Chores' },
  { id: 'routines', label: 'Routines' },
  { id: 'tasks', label: 'Shared tasks' },
  { id: 'shopping', label: 'Shopping lists' },
  { id: 'recipes', label: 'Recipes' },
  { id: 'board', label: 'Bulletin Board' },
  { id: 'feed', label: 'Family Feed' },
  { id: 'maintenance', label: 'Maintenance' },
  { id: 'profiles', label: 'Family members' },
  { id: 'wakeclock', label: 'Wake Up Clock' },
  { id: 'photos', label: 'Photos' },
  { id: 'cameras', label: 'Cameras' },
];

export function moduleWords(modules: string[]): string {
  if (modules.length === 0) return 'Nothing but the clock';
  return modules.map((m) => viewerModules.find((v) => v.id === m)?.label ?? m).join(', ');
}

export function ruleWords(days: number[], start: number, end: number, hhmm: (m: number) => string): string {
  const d = [...days].sort((a, b) => a - b);
  const names = d.length === 7 ? 'Every day' : d.length === 5 && d.join() === '0,1,2,3,4' ? 'Weekdays' : d.length === 2 && d.join() === '5,6' ? 'Weekends' : d.map((x) => weekdayNames[x].slice(0, 3)).join(', ');
  return `${names}, ${hhmm(start)} to ${hhmm(end)}${end < start ? ' (into the next day)' : ''}`;
}

/** Sizes of a catalog tile as numbers. */
export const parseSize = (s: string): { w: number; h: number } => {
  const [w, h] = s.split('x').map(Number);
  return { w, h };
};
