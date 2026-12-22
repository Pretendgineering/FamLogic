// The places a signed-in person can go. The same destinations, names, order and
// icon paths as the Android bottom bar (Home, Tasks, Groups), with Calendar beside
// them until Android has its calendar screens. Icons are 24 by 24 line paths.
export type Section = 'home' | 'tasks' | 'calendar' | 'groups';

export interface Destination {
  id: Section;
  label: string;
  icon: string;
}

export const destinations: Destination[] = [
  { id: 'home', label: 'Home', icon: 'M3 11l9-8 9 8v10h-6v-6H9v6H3V11z' },
  { id: 'tasks', label: 'Tasks', icon: 'M5 13l4 4L19 7' },
  { id: 'calendar', label: 'Calendar', icon: 'M4 6h16v14H4zM4 10h16M8 3v4M16 3v4' },
  { id: 'groups', label: 'Groups', icon: 'M16 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M2 20c0-3 3-5 6-5s6 2 6 5M14 15c3 0 8 1 8 5' },
];

/** The destination a location hash names; Home when it names none we know. */
export function fromHash(hash: string): Section {
  const id = hash.replace(/^#\/?/, '').split(/[/?]/)[0];
  return destinations.find((d) => d.id === id)?.id ?? 'home';
}

export function toHash(s: Section): string {
  return `#/${s}`;
}
