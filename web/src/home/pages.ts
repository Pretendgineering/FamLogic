// Names for Home pages. A page is `row / pageRows`; its name is an optional
// entry in `pageNames` by page number, and an unnamed page reads "Page N".
import type { Layout } from './grid';

export const MAX_PAGE_NAME = 40;
export const MAX_PAGE_NAMES = 20;

export const pageLabel = (names: string[] | undefined, page: number): string => names?.[page]?.trim() || `Page ${page + 1}`;

/** The layout with one page renamed; a blank name makes the page unnamed again. Pages past the limit stay unnamed. */
export function withPageName(l: Layout, page: number, name: string): Layout {
  if (page < 0 || page >= MAX_PAGE_NAMES) return l;
  const next = [...(l.pageNames ?? [])];
  while (next.length <= page) next.push('');
  next[page] = Array.from(name.trim()).slice(0, MAX_PAGE_NAME).join('');
  while (next.length > 0 && next[next.length - 1] === '') next.pop();
  const { pageNames: _old, ...rest } = l;
  void _old;
  return next.length > 0 ? { ...rest, pageNames: next } : rest;
}
