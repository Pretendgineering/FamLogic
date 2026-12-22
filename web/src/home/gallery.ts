// The tile gallery: what each size of a tile looks like on this device's grid,
// before it is added.
export type GalleryTile = { id: string; label: string; sizes: string[]; essential?: Record<string, string> };

export const sizeWords = (size: string): string => size.replace('x', ' by ');

/** A size's preview box on a mock Home `columns` wide whose width is `mock` (any unit): cells are square. */
export function previewBox(size: string, columns: number, mock: number): { w: number; h: number } {
  const [w, h] = size.split('x').map(Number);
  const cell = mock / Math.max(columns, 1);
  return { w: w * cell, h: h * cell };
}

/** What the tile shows at a size: the catalog's own words, or a plain fallback. */
export const showsAt = (t: GalleryTile, size: string): string => t.essential?.[size] ?? t.label;

/** Tiles in the order shown: by name, ignoring case. */
export const sorted = (tiles: GalleryTile[]): GalleryTile[] => [...tiles].sort((a, b) => a.label.localeCompare(b.label, undefined, { sensitivity: 'base' }));
