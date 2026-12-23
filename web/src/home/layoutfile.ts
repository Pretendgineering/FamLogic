// Layout files (spec 03K, IDEA-023): a page or a whole layout leaves Home as a file and comes back as new pages.
// A file carries structure only. Anything that names a person's own thing (a checklist, a camera, a board or board
// note, a note's own words, the apps in a launcher folder, the groups a tile reads) is left out, so the tile asks the
// person who imports it to choose again. Importing adds pages after the existing ones and never replaces anything.
import { MAX_PAGE_NAME, MAX_PAGE_NAMES } from './pages';
import type { Item, Layout } from './grid';

export const FORMAT = 'famlogic-home-layout';
export const FILE_VERSION = 1;
/** The same ceiling the server holds a layout to. */
export const MAX_TILES = 200;
/** Settings that point at, or hold, something private; never written to a file. */
export const PRIVATE_SETTINGS = ['list', 'camera', 'board', 'notice', 'text', 'apps', 'source'] as const;

export type FilePage = { name?: string; items: { tile: string; w: number; h: number; col: number; row: number; settings?: Record<string, unknown> }[] };
export type LayoutFile = { format: typeof FORMAT; version: number; columns: number; pageRows: number; pages: FilePage[] };
export type CatalogTile = { id: string; sizes: string[] };

const strip = (s: Record<string, unknown> | undefined): Record<string, unknown> | undefined => {
  if (!s) return undefined;
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(s)) if (!(PRIVATE_SETTINGS as readonly string[]).includes(k)) out[k] = v;
  return Object.keys(out).length > 0 ? out : undefined;
};

/** The file for one page (0-based) or, with no page, the whole layout. Rows are made relative to the page. */
export function toFile(layout: Layout, page?: number): LayoutFile {
  const count = Math.max(1, Math.ceil(Math.max(0, ...layout.items.map((i) => i.row + i.h)) / layout.pageRows));
  const wanted = page === undefined ? Array.from({ length: count }, (_, p) => p) : [page];
  const pages = wanted.map((p): FilePage => {
    const items = layout.items
      .filter((i) => Math.floor(i.row / layout.pageRows) === p)
      .map((i) => ({ tile: i.tile, w: i.w, h: i.h, col: i.col, row: i.row - p * layout.pageRows, ...(strip(i.settings) ? { settings: strip(i.settings) } : {}) }));
    const name = layout.pageNames?.[p]?.trim();
    return { ...(name ? { name } : {}), items };
  });
  return { format: FORMAT, version: FILE_VERSION, columns: layout.columns, pageRows: layout.pageRows, pages };
}

export type Preview = { pages: number; tiles: number; needChoosing: number; skipped: string[] };
const isInt = (n: unknown, lo: number, hi: number): n is number => typeof n === 'number' && Number.isInteger(n) && n >= lo && n <= hi;

/** Reads a file's text. Returns the problem as words when it is not a FamLogic layout file; never throws. */
export function readFile(text: string): { file: LayoutFile } | { error: string } {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return { error: 'This is not a FamLogic layout file.' };
  }
  const r = raw as Partial<LayoutFile> | null;
  if (!r || typeof r !== 'object' || r.format !== FORMAT) return { error: 'This is not a FamLogic layout file.' };
  if (!isInt(r.version, 1, 1_000)) return { error: 'This is not a FamLogic layout file.' };
  if (r.version > FILE_VERSION) return { error: 'This layout file is from a newer version of FamLogic.' };
  if (!isInt(r.columns, 1, 24) || !isInt(r.pageRows, 1, 48) || !Array.isArray(r.pages) || r.pages.length === 0 || r.pages.length > MAX_PAGE_NAMES) {
    return { error: 'This layout file cannot be read.' };
  }
  const pages: FilePage[] = [];
  for (const p of r.pages) {
    if (!p || typeof p !== 'object' || !Array.isArray(p.items) || p.items.length > MAX_TILES) return { error: 'This layout file cannot be read.' };
    const items: FilePage['items'] = [];
    for (const i of p.items) {
      if (!i || typeof i.tile !== 'string' || i.tile.length > 64 || !isInt(i.w, 1, r.columns) || !isInt(i.h, 1, r.pageRows) || !isInt(i.col, 0, r.columns - 1) || !isInt(i.row, 0, r.pageRows - 1)) {
        return { error: 'This layout file cannot be read.' };
      }
      const s = i.settings && typeof i.settings === 'object' && !Array.isArray(i.settings) ? strip(i.settings as Record<string, unknown>) : undefined;
      items.push({ tile: i.tile, w: i.w, h: i.h, col: i.col, row: i.row, ...(s ? { settings: s } : {}) });
    }
    const name = typeof p.name === 'string' ? Array.from(p.name.trim()).slice(0, MAX_PAGE_NAME).join('') : '';
    pages.push({ ...(name ? { name } : {}), items });
  }
  return { file: { format: FORMAT, version: r.version, columns: r.columns, pageRows: r.pageRows, pages } };
}

export type Placed = { layout: Layout; preview: Preview };

/**
 * Adds the file's pages after the existing ones. Tiles this version does not know, tiles that do not fit this
 * screen's columns or rows, and anything past the limits are left out and named in the preview. Nothing existing changes.
 * `catalog` lists the tiles that can be placed; `ids` makes a fresh id for a placed tile.
 */
export function place(layout: Layout, file: LayoutFile, catalog: CatalogTile[], ids: (tile: string, n: number) => string): Placed {
  const known = new Map(catalog.map((t) => [t.id, t]));
  const existing = Math.max(1, Math.ceil(Math.max(0, ...layout.items.map((i) => i.row + i.h)) / layout.pageRows));
  const names = [...(layout.pageNames ?? [])];
  const items = layout.items.map((i) => ({ ...i }));
  const skipped: string[] = [];
  let added = 0;
  let pagesAdded = 0;
  let choosing = 0;
  file.pages.forEach((p) => {
    const page = existing + pagesAdded;
    if (page >= MAX_PAGE_NAMES) { skipped.push('Pages past the limit of 20'); return; }
    const placed: Item[] = [];
    for (const i of p.items) {
      const t = known.get(i.tile);
      if (!t) { skipped.push('A tile this version does not have'); continue; }
      if (i.col + i.w > layout.columns || i.row + i.h > layout.pageRows || i.h > layout.pageRows) { skipped.push(`${i.tile} does not fit this screen`); continue; }
      if (!t.sizes.includes(`${i.w}x${i.h}`)) { skipped.push(`${i.tile} is not offered at that size`); continue; }
      if (items.length + placed.length >= MAX_TILES) { skipped.push('Tiles past the limit of 200'); continue; }
      placed.push({ id: ids(i.tile, items.length + placed.length), tile: i.tile, w: i.w, h: i.h, col: i.col, row: page * layout.pageRows + i.row, ...(i.settings ? { settings: { ...i.settings } } : {}) });
    }
    items.push(...placed);
    added += placed.length;
    choosing += placed.filter((i) => catalogNeedsChoice(i.tile)).length;
    while (names.length < page) names.push('');
    if (p.name) names[page] = p.name;
    pagesAdded++;
  });
  const out: Layout = { ...layout, items, ...(names.some((n) => n) ? { pageNames: trimNames(names) } : {}) };
  return { layout: out, preview: { pages: pagesAdded, tiles: added, needChoosing: choosing, skipped: [...new Set(skipped)] } };
}

const trimNames = (n: string[]) => {
  const c = [...n];
  while (c.length > 0 && c[c.length - 1] === '') c.pop();
  return c;
};

/** Tiles whose own setting names something the importer must choose (a checklist, camera, board or board note). */
const CHOOSY = new Set(['checklists', 'camera.mine', 'board', 'note']);
const catalogNeedsChoice = (tile: string) => CHOOSY.has(tile);
