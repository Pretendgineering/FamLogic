// Who the Family members tile shows: living people, not pets or remembered cards.
import type { Profile } from '../api/client';

export const people = (list: Profile[]): Profile[] => list.filter((p) => !p.species && !p.memorial);

// What goes inside a person's badge: their own icon, else the first letter of the name they go by.
export const badgeOf = (p: Profile): string => p.emoji || Array.from((p.preferredName || p.name).trim())[0]?.toUpperCase() || '?';

export const shownName = (p: Profile): string => p.preferredName || p.name;

// A badge colour is the person's own; anything that is not #rrggbb is ignored.
export const ringOf = (p: Profile): string => (/^#[0-9a-fA-F]{6}$/.test(p.color) ? p.color : '');
