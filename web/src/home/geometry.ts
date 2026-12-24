// Where things are on the Home grid: which surface a screen is, how many columns
// it gets, and which cell a pointer is over. Pure, so it is unit-tested.
import type { Item, Layout } from './grid';

export type Surface = 'phone' | 'tablet' | 'desktop';

/** Same breakpoints as the design tokens: narrow below 600, medium to 959, wide from 960. */
export function surfaceFor(width: number): Surface {
  return width < 600 ? 'phone' : width < 960 ? 'tablet' : 'desktop';
}

export function gridFor(s: Surface): { columns: number; pageRows: number } {
  // A starter's tiles are two columns wide, so a phone shows one tile per row and a tablet or
  // desktop two across. Saved layouts keep the grid they were saved with.
  return { phone: { columns: 2, pageRows: 8 }, tablet: { columns: 4, pageRows: 6 }, desktop: { columns: 4, pageRows: 6 } }[s];
}

/** The cell a dragged tile's top-left corner should land on, given where it was grabbed. */
export function cellAt(
  box: { left: number; top: number; width: number; cellH: number },
  columns: number,
  point: { x: number; y: number },
  grab: { dx: number; dy: number },
  item: Pick<Item, 'w' | 'h'>,
): { col: number; row: number } {
  const cellW = box.width / columns;
  const col = Math.round((point.x - grab.dx - box.left) / cellW);
  const row = Math.round((point.y - grab.dy - box.top) / box.cellH);
  void item;
  return { col: Math.max(0, col), row: Math.max(0, row) };
}

/** Pages to show: every page that holds a tile, plus one blank page while arranging so a tile can start a new page. */
export function pageCount(l: Layout, arranging: boolean): number {
  const used = l.items.reduce((m, i) => Math.max(m, Math.floor((i.row + i.h - 1) / l.pageRows) + 1), 1);
  return arranging ? used + 1 : used;
}

/** One-cell keyboard moves for Alt + arrow keys. */
export function keyStep(key: string): { dc: number; dr: number } | null {
  switch (key) {
    case 'ArrowLeft': return { dc: -1, dr: 0 };
    case 'ArrowRight': return { dc: 1, dr: 0 };
    case 'ArrowUp': return { dc: 0, dr: -1 };
    case 'ArrowDown': return { dc: 0, dr: 1 };
    default: return null;
  }
}

/** Words for a screen reader after a move. */
export function describeMove(label: string, item: Pick<Item, 'col' | 'row'>, pageRows: number): string {
  return `${label} moved to column ${item.col + 1}, row ${(item.row % pageRows) + 1}, page ${Math.floor(item.row / pageRows) + 1}.`;
}

/** The CSS grid lines a tile occupies. Home and the simulator both use this, so their coordinates match. */
export function placement(item: Pick<Item, 'col' | 'row' | 'w' | 'h'>): { column: string; row: string } {
  return { column: `${item.col + 1} / span ${item.w}`, row: `${item.row + 1} / span ${item.h}` };
}
