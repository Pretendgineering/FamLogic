// Every place the navigation can show. One list drives both layouts: the rail
// beside the page on a tablet or desktop, and the bar along the bottom of a
// phone (which keeps five). A place is shown only when the person may use it;
// the server still decides every action. Icons are 24 by 24 line paths.
import { destinations, type Section } from './sections';
import type { FeatureId } from './features';

export interface Place {
  id: string;
  label: string;
  icon: string;
  /** Where it goes: the location hash. */
  href: string;
  /** A feature place is listed only when Groups would list that feature. */
  feature?: FeatureId;
  /** Its position in the rail, top to bottom (the foot of the rail sorts last). */
  rail: number;
  /** Its position in the phone bar, or none when the phone does not show it. */
  bar?: number;
  /** Set apart at the foot of the rail. */
  foot?: boolean;
}

const icon = (id: Section) => destinations.find((d) => d.id === id)!.icon;

export const places: Place[] = [
  { id: 'home', label: 'Home', icon: icon('home'), href: '#/home', rail: 1, bar: 1 },
  { id: 'calendar', label: 'Calendar', icon: icon('calendar'), href: '#/calendar', rail: 2, bar: 2 },
  { id: 'chat', label: 'Chat', icon: 'M4 5h16v11H9l-5 4V5z', href: '#/groups/chat', feature: 'chat', rail: 3, bar: 4 },
  { id: 'map', label: 'Map', icon: 'M12 21s7-6.2 7-11a7 7 0 1 0-14 0c0 4.8 7 11 7 11zM12 12.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5', href: '#/groups/map', feature: 'map', rail: 4 },
  { id: 'tasks', label: 'Tasks', icon: icon('tasks'), href: '#/tasks', rail: 5, bar: 3 },
  { id: 'meals', label: 'Meals', icon: 'M7 3v8M5 3v5a2 2 0 0 0 4 0V3M7 11v10M17 3c-2 2-3 5-3 8h3v10M17 3v8', href: '#/groups/meals', feature: 'meals', rail: 6 },
  { id: 'safety', label: 'Safety', icon: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6l8-3zM9 12l2 2 4-4', href: '#/groups/safety', feature: 'safety', rail: 7 },
  { id: 'profiles', label: 'Profiles', icon: 'M3 6h18v12H3zM8 11h.01M5.5 16c.5-2 5-2 5 0M14 10h4M14 14h4', href: '#/groups/profiles', feature: 'profiles', rail: 8 },
  { id: 'maintenance', label: 'Maintenance', icon: 'M14.7 6.3a4 4 0 0 0-5 5L3 18l3 3 6.7-6.7a4 4 0 0 0 5-5l-2.4 2.4-2.6-.6-.6-2.6 2.6-2.2z', href: '#/groups/maintenance', feature: 'maintenance', rail: 9 },
  { id: 'trips', label: 'Trips', icon: 'M4 8h16v12H4zM9 8V5h6v3M4 13h16', href: '#/groups/trips', feature: 'trips', rail: 10 },
  { id: 'ledger', label: 'Budget', icon: 'M3 7h16a2 2 0 0 1 2 2v9H5a2 2 0 0 1-2-2V7zM3 7l12-3v3M16 13h2', href: '#/groups/ledger', feature: 'ledger', rail: 11 },
  { id: 'tools', label: 'Tools', icon: 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z', href: '#/groups/tools', feature: 'tools', rail: 12 },
  { id: 'groups', label: 'Groups', icon: icon('groups'), href: '#/groups', rail: 20, bar: 5, foot: true },
  { id: 'settings', label: 'Settings', icon: 'M4 7h10M18 7h2M4 17h2M10 17h10M16 4v6M8 14v6', href: '#/groups/appearance', feature: 'appearance', rail: 21, foot: true },
];

/** The places a person may use, given the features Groups lists for them. */
export function placesFor(listed: readonly { id: string }[]): Place[] {
  const ok = new Set(listed.map((f) => f.id));
  return places.filter((p) => !p.feature || ok.has(p.feature));
}

/** The place the current screen belongs to, so it is the one marked as current. */
export function currentPlace(section: Section, feature: FeatureId | null, shown: readonly Place[]): string {
  if (feature) {
    const own = shown.find((p) => p.feature === feature);
    return own ? own.id : 'groups';
  }
  return section;
}
