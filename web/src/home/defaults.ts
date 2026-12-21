// The Home a person sees before they have saved one. It is a starting point, not
// a saved layout, so an intentionally blank Home is never mistaken for it.
import { add, type Layout } from './grid';

export function defaultLayout(columns: number, pageRows: number): Layout {
  let l: Layout = { columns, pageRows, items: [] };
  l = add(l, { id: 'clock-1', tile: 'clock', w: 2, h: 1 }).layout;
  l = add(l, { id: 'group-1', tile: 'group.summary', w: 2, h: 1 }).layout;
  return l;
}
