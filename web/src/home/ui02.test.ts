// UI-02: every offered grid can use its last column, a short page next to a blank page
// is still measured, and the coordinates the page draws are the ones saved.
import { describe, expect, it } from 'vitest';
import { add, invalid, lastUsedColumn, type Layout } from './grid';
import { gridFor, placement, type Surface } from './geometry';
import { defaultLayout } from './defaults';

const surfaces: Surface[] = ['phone', 'tablet', 'desktop'];

describe('UI-02 last column', () => {
  for (const s of surfaces) {
    const { columns, pageRows } = gridFor(s);
    it(`${s}: a tile can sit in the last of ${columns} columns and the layout stays valid`, () => {
      const l: Layout = { columns, pageRows, items: [{ id: 'a', tile: 'clock', w: 1, h: 1, col: columns - 1, row: 0 }] };
      expect(invalid(l)).toBeNull();
      expect(lastUsedColumn(l)).toBe(columns - 1);
    });
    it(`${s}: a wide tile ending at the edge reaches the last column`, () => {
      const l: Layout = { columns, pageRows, items: [{ id: 'a', tile: 'clock', w: 2, h: 1, col: columns - 2, row: 0 }] };
      expect(invalid(l)).toBeNull();
      expect(lastUsedColumn(l)).toBe(columns - 1);
    });
    it(`${s}: a short first page next to a blank page still counts the used column`, () => {
      const l: Layout = { columns, pageRows, items: [{ id: 'a', tile: 'clock', w: 1, h: 1, col: columns - 1, row: pageRows * 2 }] };
      expect(invalid(l)).toBeNull();
      expect(lastUsedColumn(l)).toBe(columns - 1);
    });
    it(`${s}: tiles added to the default fill rows across the whole width`, () => {
      let l = defaultLayout(columns, pageRows);
      for (let i = 0; i < columns; i++) l = add(l, { id: `c${i}`, tile: 'clock', w: 1, h: 1 }).layout;
      expect(lastUsedColumn(l)).toBe(columns - 1);
    });
  }
  it('the drawn grid lines are the saved coordinates, one to one', () => {
    expect(placement({ col: 3, row: 7, w: 1, h: 2 })).toEqual({ column: '4 / span 1', row: '8 / span 2' });
  });
});
