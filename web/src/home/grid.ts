// The Home grid engine (spec: Grid rules, design trial D10). Pure and
// deterministic, so the same fixtures can prove the same result on every client.
//
import type { HomePageRules } from '../api/client';

// A layout keeps each tile at a stable logical place. Rearranging tries, in
// order: an open drop, a swap with an equal-sized tile, (when the policy allows)
// shrinking neighbours within their minimum, then pushing neighbours down. Gaps
// the person left are never closed except by Compact. Every operation returns the
// previous layout, so undo is exact.
export type Item = { id: string; tile: string; w: number; h: number; col: number; row: number; settings?: Record<string, unknown> };
export type Layout = { columns: number; pageRows: number; items: Item[]; pageNames?: string[]; pageRules?: HomePageRules };
export type Policy = 'push' | 'shrink';
export type Mode = 'open' | 'swap' | 'shrink' | 'push' | 'unchanged' | 'refused';
export type Result = { layout: Layout; undo: Layout; mode: Mode; moved: string[] };
/** Sizes a tile may take, smallest last, as offered by the catalog. */
export type SizesOf = (tile: string) => { w: number; h: number }[];

const clone = (l: Layout): Layout => ({ ...l, items: l.items.map((i) => ({ ...i })) });
const overlap = (a: Item, b: Item) =>
  a.col < b.col + b.w && b.col < a.col + a.w && a.row < b.row + b.h && b.row < a.row + a.h;
const page = (row: number, rows: number) => Math.floor(row / rows);
const straddles = (i: Item, rows: number) => page(i.row, rows) !== page(i.row + i.h - 1, rows);

/** True when two items overlap, leave the grid sideways, or cross a page boundary. */
export function invalid(l: Layout): string | null {
  for (const i of l.items) {
    if (i.col < 0 || i.col + i.w > l.columns) return `${i.id} leaves the grid`;
    if (i.row < 0) return `${i.id} is above the grid`;
    if (i.h > l.pageRows) return `${i.id} is taller than a page`;
    if (straddles(i, l.pageRows)) return `${i.id} crosses a page boundary`;
  }
  for (let a = 0; a < l.items.length; a++)
    for (let b = a + 1; b < l.items.length; b++)
      if (overlap(l.items[a], l.items[b])) return `${l.items[a].id} overlaps ${l.items[b].id}`;
  return null;
}

/** Keep an item inside the grid and inside one page. */
function clampItem(i: Item, l: Layout): Item {
  const col = Math.max(0, Math.min(i.col, l.columns - i.w));
  let row = Math.max(0, i.row);
  if (straddles({ ...i, row }, l.pageRows)) row = (page(row, l.pageRows) + 1) * l.pageRows - i.h;
  return { ...i, col, row };
}

/** The last column any item reaches, so a short page next to a blank page is still measured. */
export function lastUsedColumn(l: Layout): number {
  return l.items.reduce((m, i) => Math.max(m, i.col + i.w - 1), -1);
}

/** Resolve overlaps by pushing the tiles that were in the way down, nearest first. */
function pushClear(l: Layout, fixedId: string, moved: Set<string>): void {
  const rows = l.pageRows;
  for (let guard = 0; guard < 10_000; guard++) {
    let hit: [Item, Item] | null = null;
    outer: for (const a of l.items)
      for (const b of l.items) {
        if (a === b || !overlap(a, b)) continue;
        // The tile that was already settled stays; the other one gives way.
        const staying = a.id === fixedId || (b.id !== fixedId && (a.row < b.row || (a.row === b.row && a.col <= b.col))) ? a : b;
        const giving = staying === a ? b : a;
        hit = [staying, giving];
        break outer;
      }
    if (!hit) return;
    const [staying, giving] = hit;
    let row = staying.row + staying.h;
    if (straddles({ ...giving, row }, rows)) row = (page(row, rows) + 1) * rows;
    giving.row = row;
    moved.add(giving.id);
  }
  throw new Error('grid did not settle');
}

/** Move one item so its top-left corner is at (col,row). */
export function move(layout: Layout, id: string, col: number, row: number, policy: Policy = 'push', sizesOf?: SizesOf): Result {
  const undo = clone(layout);
  const next = clone(layout);
  const me = next.items.find((i) => i.id === id);
  if (!me) return { layout: undo, undo, mode: 'refused', moved: [] };
  const target = clampItem({ ...me, col, row }, next);
  if (target.col === me.col && target.row === me.row) return { layout: undo, undo, mode: 'unchanged', moved: [] };
  const others = next.items.filter((i) => i.id !== id);
  const hits = others.filter((o) => overlap(target, o));

  if (hits.length === 0) {
    me.col = target.col;
    me.row = target.row;
    return { layout: next, undo, mode: 'open', moved: [id] };
  }

  if (hits.length === 1 && hits[0].w === me.w && hits[0].h === me.h && target.col === hits[0].col && target.row === hits[0].row) {
    const other = hits[0];
    other.col = me.col;
    other.row = me.row;
    me.col = target.col;
    me.row = target.row;
    return { layout: next, undo, mode: 'swap', moved: [id, other.id] };
  }

  if (policy === 'shrink' && sizesOf) {
    const shrunk: Item[] = [];
    let ok = true;
    for (const h of hits) {
      const smaller = sizesOf(h.tile)
        .filter((s) => s.w * s.h < h.w * h.h)
        .sort((a, b) => b.w * b.h - a.w * a.h)
        .find((s) => !overlap(target, { ...h, w: s.w, h: s.h }));
      if (!smaller) { ok = false; break; }
      shrunk.push({ ...h, w: smaller.w, h: smaller.h });
    }
    if (ok) {
      me.col = target.col;
      me.row = target.row;
      for (const s of shrunk) {
        const o = next.items.find((i) => i.id === s.id)!;
        o.w = s.w;
        o.h = s.h;
      }
      if (!invalid(next)) return { layout: next, undo, mode: 'shrink', moved: [id, ...shrunk.map((s) => s.id)] };
      return finishPush(layout, undo, id, target);
    }
  }
  return finishPush(layout, undo, id, target);
}

function finishPush(layout: Layout, undo: Layout, id: string, target: Item): Result {
  const next = clone(layout);
  const me = next.items.find((i) => i.id === id)!;
  me.col = target.col;
  me.row = target.row;
  const moved = new Set<string>([id]);
  pushClear(next, id, moved);
  return { layout: next, undo, mode: 'push', moved: [...moved] };
}

/** Pack every page's tiles upward, left to right. This is the only operation that closes gaps. */
export function compact(layout: Layout): Result {
  const undo = clone(layout);
  const next = clone(layout);
  const moved: string[] = [];
  const order = [...next.items].sort((a, b) => page(a.row, next.pageRows) - page(b.row, next.pageRows) || a.row - b.row || a.col - b.col);
  const placed: Item[] = [];
  for (const it of order) {
    const top = page(it.row, next.pageRows) * next.pageRows;
    let row = it.row;
    while (row > top && !placed.some((p) => overlap({ ...it, row: row - 1 }, p))) row--;
    if (row !== it.row) { it.row = row; moved.push(it.id); }
    placed.push(it);
  }
  return { layout: next, undo, mode: moved.length ? 'open' : 'unchanged', moved };
}

/** Add a tile at the first free place, scanning pages top to bottom. */
export function add(layout: Layout, item: Omit<Item, 'col' | 'row'>): Result {
  const undo = clone(layout);
  const next = clone(layout);
  for (let row = 0; row < 10_000; row++) {
    if (straddles({ ...item, col: 0, row }, next.pageRows)) continue;
    for (let col = 0; col + item.w <= next.columns; col++) {
      const cand = { ...item, col, row };
      if (!next.items.some((o) => overlap(cand, o))) {
        next.items.push(cand);
        return { layout: next, undo, mode: 'open', moved: [item.id] };
      }
    }
  }
  return { layout: undo, undo, mode: 'refused', moved: [] };
}

export function remove(layout: Layout, id: string): Result {
  const undo = clone(layout);
  const next = clone(layout);
  next.items = next.items.filter((i) => i.id !== id);
  return { layout: next, undo, mode: next.items.length === layout.items.length ? 'unchanged' : 'open', moved: [id] };
}
