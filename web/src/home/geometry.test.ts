import { describe, expect, it } from 'vitest';
import { cellAt, describeMove, gridFor, keyStep, pageCount, surfaceFor } from './geometry';
import { defaultLayout } from './defaults';
import { invalid } from './grid';

describe('surfaces', () => {
  it('follow the design breakpoints', () => {
    expect(surfaceFor(390)).toBe('phone');
    expect(surfaceFor(599)).toBe('phone');
    expect(surfaceFor(600)).toBe('tablet');
    expect(surfaceFor(959)).toBe('tablet');
    expect(surfaceFor(960)).toBe('desktop');
  });
  it('give wider screens at least as many columns', () => {
    expect(gridFor('phone').columns).toBeLessThan(gridFor('tablet').columns);
    expect(gridFor('tablet').columns).toBeLessThanOrEqual(gridFor('desktop').columns);
  });
});

describe('pointer to cell', () => {
  const box = { left: 10, top: 100, width: 400, cellH: 80 };
  it('maps the grabbed corner to a cell and never goes negative', () => {
    expect(cellAt(box, 4, { x: 110, y: 180 }, { dx: 0, dy: 0 }, { w: 1, h: 1 })).toEqual({ col: 1, row: 1 });
    expect(cellAt(box, 4, { x: -50, y: 0 }, { dx: 0, dy: 0 }, { w: 1, h: 1 })).toEqual({ col: 0, row: 0 });
  });
  it('accounts for where in the tile it was grabbed', () => {
    expect(cellAt(box, 4, { x: 210, y: 180 }, { dx: 100, dy: 0 }, { w: 2, h: 1 })).toEqual({ col: 1, row: 1 });
  });
  it('reaches the last column', () => {
    expect(cellAt(box, 5, { x: 10 + 4 * 80 + 5, y: 100 }, { dx: 0, dy: 0 }, { w: 1, h: 1 }).col).toBe(4);
  });
});

describe('pages', () => {
  it('count the pages that hold tiles, plus a spare while arranging', () => {
    const l = defaultLayout(4, 6);
    expect(pageCount(l, false)).toBe(1);
    expect(pageCount(l, true)).toBe(2);
    expect(pageCount({ ...l, items: [] }, false)).toBe(1);
  });
});

describe('keyboard and screen reader', () => {
  it('steps one cell with an arrow key', () => {
    expect(keyStep('ArrowLeft')).toEqual({ dc: -1, dr: 0 });
    expect(keyStep('ArrowDown')).toEqual({ dc: 0, dr: 1 });
    expect(keyStep('a')).toBeNull();
  });
  it('says where a tile went in words', () => {
    expect(describeMove('Clock', { col: 1, row: 7 }, 6)).toBe('Clock moved to column 2, row 2, page 2.');
  });
});

describe('default Home', () => {
  it('is valid on every surface', () => {
    for (const s of ['phone', 'tablet', 'desktop'] as const) {
      const { columns, pageRows } = gridFor(s);
      const l = defaultLayout(columns, pageRows);
      expect(invalid(l)).toBeNull();
      expect(l.items.length).toBeGreaterThan(0);
    }
  });
});
