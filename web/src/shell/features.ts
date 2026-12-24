// The screens under Groups. Groups shows a short list of them; each opens on its own
// screen at #/groups/<id>, so the page stays short and the back button works. The list is
// permission-aware: a person sees a feature only when the server lets them view it.
// A screen hiding something is never the control; the server still decides every action.
export type FeatureId = 'people' | 'chat' | 'tools' | 'map' | 'safety' | 'meals' | 'pantry' | 'recipes' | 'profiles' | 'contacts' | 'maintenance' | 'trips' | 'ledger' | 'vault' | 'displays' | 'cameras' | 'screentime' | 'server' | 'notifications' | 'agents' | 'export' | 'dayprofiles' | 'health' | 'appearance';

export interface Feature {
  id: FeatureId;
  label: string;
  hint: string;
  /** The permission area whose view action decides; none means everyone in the group. */
  area?: string;
  admin?: 'group' | 'server';
  /** Viewing is decided one camera at a time, so it is listed for a Group Admin (who sets cameras up) or someone who may see at least one. */
  needsCamera?: boolean;
  /** The heading it is listed under (Proposed: the flat list had grown past twenty). */
  section: Section;
}

export type Section = 'household' | 'people' | 'safety' | 'account';

/** The headings in the order they are shown. */
export const sections: { id: Section; label: string }[] = [
  { id: 'household', label: 'Household' },
  { id: 'people', label: 'People' },
  { id: 'safety', label: 'Safety and screens' },
  { id: 'account', label: 'You and this server' },
];

export const features: Feature[] = [
  { id: 'people', label: 'People', hint: 'Who is in this group, invitations and roles', section: 'people' },
  { id: 'chat', label: 'Chat', hint: 'Talk with the group or with one person', area: 'chat', section: 'people' },
  { id: 'meals', label: 'Meal plan', hint: 'Plan the week and send shopping to a checklist', area: 'meals', section: 'household' },
  { id: 'recipes', label: 'Recipes', hint: 'Keep and scale recipes', area: 'recipes', section: 'household' },
  { id: 'pantry', label: 'Pantry', hint: 'What is on hand', area: 'pantry', section: 'household' },
  { id: 'tools', label: 'Tools', hint: 'Timers, timelines and more', area: 'tools', section: 'safety' },
  { id: 'map', label: 'Map', hint: 'Who shares where, and your saved places', area: 'map', section: 'safety' },
  { id: 'safety', label: 'Safety', hint: 'Check in, arrival windows and who to tell', area: 'safety', section: 'safety' },
  { id: 'dayprofiles', label: 'Day profiles', hint: 'School days, sick days, custody days and what each means', area: 'dayprofiles', section: 'people' },
  { id: 'profiles', label: 'Profiles', hint: 'People and pets in the family', area: 'profiles', section: 'people' },
  { id: 'health', label: 'Health', hint: 'Your own measurements, water and sleep, private to you', area: 'health', section: 'people' },
  { id: 'contacts', label: 'Contacts', hint: 'Shared address book', section: 'people' },
  { id: 'maintenance', label: 'Maintenance', hint: 'Home, vehicles and renewals', area: 'maintenance', section: 'household' },
  { id: 'trips', label: 'Trips', hint: 'Plan a trip and its itinerary', area: 'trips', section: 'household' },
  { id: 'ledger', label: 'Budget', hint: 'Your own private accounts and transactions', area: 'ledger', section: 'household' },
  { id: 'displays', label: 'Family Display', hint: 'Shared screens, pages and what they show', area: 'display', section: 'safety' },
  { id: 'cameras', label: 'Cameras', hint: 'Pictures from home cameras, when you are allowed to see them', needsCamera: true, section: 'safety' },
  { id: 'screentime', label: 'Screen time', hint: 'Devices, app rules and requests for a child\'s phone', area: 'launcher', section: 'safety' },
  { id: 'vault', label: 'Vault', hint: 'Sealed family documents', admin: 'group', section: 'account' },
  { id: 'server', label: 'This server', hint: 'Backups and health', admin: 'server', section: 'account' },
  { id: 'notifications', label: 'Notifications', hint: 'Mute, quiet hours and what shows', section: 'account' },
  { id: 'agents', label: 'AI and API access', hint: 'Credentials for scripts and agents', area: 'api', section: 'account' },
  { id: 'export', label: 'Export my data', hint: 'Download your own records', section: 'account' },
  { id: 'appearance', label: 'Appearance', hint: 'View, theme and colors', section: 'account' },
];

export interface Viewer {
  isGroupAdmin: boolean;
  serverAdmin: boolean;
  /** `area` names the person may view, from their effective permissions. */
  viewable: Set<string>;
  /** Whether the server lists at least one camera this person may see. */
  hasCameras?: boolean;
}

export function visibleFeatures(v: Viewer): Feature[] {
  return features.filter((f) => {
    if (f.admin === 'group') return v.isGroupAdmin;
    if (f.admin === 'server') return v.serverAdmin;
    if (f.needsCamera) return v.isGroupAdmin || v.hasCameras === true;
    if (f.area) return v.isGroupAdmin || v.viewable.has(f.area);
    return true;
  });
}

/** The features a person may see, grouped under their headings, empty headings left out. */
export function groupedFeatures(list: Feature[]): { id: Section; label: string; items: Feature[] }[] {
  return sections.map((h) => ({ ...h, items: list.filter((f) => f.section === h.id) })).filter((h) => h.items.length > 0);
}

/** The feature a location hash names (#/groups/pantry), or null for the list itself. */
export function featureFromHash(hash: string): FeatureId | null {
  const m = hash.replace(/^#\/?/, '').split(/[?]/)[0].split('/');
  if (m[0] !== 'groups' || !m[1]) return null;
  return features.find((f) => f.id === m[1])?.id ?? null;
}

export const featureHash = (id: FeatureId) => `#/groups/${id}`;

/** An asset's link, as printed in its QR code: it opens Maintenance on that asset for a signed-in person. */
export const assetLink = (origin: string, groupId: string, assetId: string) =>
  `${origin}/#/groups/maintenance?group=${encodeURIComponent(groupId)}&asset=${encodeURIComponent(assetId)}`;

/** The group and asset an asset link names, or null. The link carries no access: the server decides who sees what. */
export function assetFromHash(hash: string): { groupId: string; assetId: string } | null {
  if (featureFromHash(hash) !== 'maintenance') return null;
  const q = new URLSearchParams(hash.split('?')[1] ?? '');
  const groupId = q.get('group');
  const assetId = q.get('asset');
  return groupId && assetId ? { groupId, assetId } : null;
}
