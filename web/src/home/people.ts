// Who the Family members tile shows: living people, not pets or remembered cards.
import type { Profile } from '../api/client';

export const people = (list: Profile[]): Profile[] => list.filter((p) => !p.species && !p.memorial);

// What goes inside a person's badge: their own icon, else the first letter of the name they go by.
export const badgeOf = (p: Profile): string => p.emoji || Array.from((p.preferredName || p.name).trim())[0]?.toUpperCase() || '?';

export const shownName = (p: Profile): string => p.preferredName || p.name;

// A badge colour is the person's own; anything that is not #rrggbb is ignored.
export const ringOf = (p: Profile): string => (/^#[0-9a-fA-F]{6}$/.test(p.color) ? p.color : '');

// The colour of a person's badge: their own card colour, else one from a fixed set picked by where they stand in the list.
export const badgePalette = ['#8e24aa', '#d81bd8', '#26c6da', '#ef6c00', '#2e7d32', '#1565c0', '#c62828', '#6d4c41'];
export const badgeFill = (own: string, index: number): string => (/^#[0-9a-fA-F]{6}$/.test(own) ? own : badgePalette[index % badgePalette.length]);

// White on a light badge would not read, so the letter goes dark when the colour is light.
export const badgeInk = (hex: string): string => {
  const n = parseInt(hex.slice(1), 16);
  const l = 0.2126 * ((n >> 16) & 255) + 0.7152 * ((n >> 8) & 255) + 0.0722 * (n & 255);
  return l > 150 ? '#1b1b1b' : '#ffffff';
};
