import type { components } from '../api/schema.gen';

export type Hit = components['schemas']['SearchHit'];
export type Filters = components['schemas']['SearchFilters'];

/** Where a hit opens: the record itself for tasks and calendar events, otherwise the module's screen, inside the hit's group. The server decides what is there. */
export function routeFor(h: Pick<Hit, 'module'> & { id?: string; kind?: string }): string {
  const one = (path: string, key: string) => (h.id ? `${path}?${key}=${encodeURIComponent(h.id)}` : path);
  switch (h.module) {
    case 'tasks': return one('#/tasks', 'task');
    case 'calendar': return h.kind === 'event' ? one('#/calendar', 'event') : '#/calendar';
    case 'recipes': return h.kind === 'recipe' ? one('#/groups/recipes', 'recipe') : '#/groups/recipes';
    case 'contacts': return h.kind === 'contact' ? one('#/groups/contacts', 'contact') : '#/groups/contacts';
    case 'profiles': return '#/groups/profiles';
    case 'board': return '#/board';
    case 'feed': return '#/feed';
    default: return '#/home';
  }
}

export const isSearchHash = (h: string) => /^#\/search(\/|\?|$)/.test(h);

/** A search the address names: #/search?q=toyota. */
export function queryFromHash(h: string): string {
  return new URLSearchParams(h.split('?')[1] ?? '').get('q') ?? '';
}

export const searchHash = (q: string) => (q.trim() ? `#/search?q=${encodeURIComponent(q.trim())}` : '#/search');

export type Section = { module: string; label: string; hits: Hit[] };

/** The hits in module order of first appearance, each module with its own label. */
export function sections(hits: Hit[], labels: Record<string, string>): Section[] {
  const out: Section[] = [];
  for (const h of hits) {
    let s = out.find((x) => x.module === h.module);
    if (!s) out.push((s = { module: h.module, label: labels[h.module] ?? h.module, hits: [] }));
    s.hits.push(h);
  }
  return out;
}

/** "/" opens Search unless the person is typing somewhere. */
export function isShortcut(e: { key: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; target: unknown }): boolean {
  if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return false;
  const t = e.target as { tagName?: string; isContentEditable?: boolean } | null;
  const tag = (t?.tagName ?? '').toLowerCase();
  return !(tag === 'input' || tag === 'textarea' || tag === 'select' || t?.isContentEditable);
}

/** A record kind in words a person reads; the server's own names stay inside. */
export function kindLabel(kind: string): string {
  const words: Record<string, string> = { single: 'Task', checklist: 'Checklist', chore: 'Chore', routine: 'Routine', event: 'Event', recipe: 'Recipe', contact: 'Contact', person: 'Person', pet: 'Pet', notice: 'Notice', post: 'Post' };
  return words[kind] ?? kind;
}

/** The record a screen was asked to open by the address, such as #/calendar?event=e1, or empty. */
export function wantedRecord(hash: string, key: string): string {
  return new URLSearchParams(hash.split('?')[1] ?? '').get(key) ?? '';
}
