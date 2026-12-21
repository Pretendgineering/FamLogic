// Turning a starter template into a layout for this screen. A template is a
// list of tiles and sizes; where they land is decided by the same grid engine
// as everything else, so the result always passes the server's rules.
import { add, type Layout } from './grid';

export type StarterTile = { tile: string; size: string };

export function placeStarter(columns: number, pageRows: number, tiles: StarterTile[]): Layout {
  let l: Layout = { columns, pageRows, items: [] };
  const seen: Record<string, number> = {};
  for (const t of tiles) {
    const [w, h] = t.size.split('x').map(Number);
    // A tile wider than this screen is narrowed to fit, never dropped silently.
    const fit = Math.min(w, columns);
    seen[t.tile] = (seen[t.tile] ?? 0) + 1;
    const r = add(l, { id: `${t.tile}-${seen[t.tile]}`, tile: t.tile, w: fit, h: Math.min(h, pageRows) });
    if (r.mode !== 'refused') l = r.layout;
  }
  return l;
}
