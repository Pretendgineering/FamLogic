import { describe, expect, it } from 'vitest';
import fixtureFile from '../../../contracts/fixtures/home-grid.json';
import { add, compact, invalid, lastUsedColumn, move, remove, type Item, type Layout, type Policy, type SizesOf } from './grid';

type Case = {
  title: string; columns: number; pageRows: number; policy: Policy;
  sizes?: Record<string, string[]>;
  items: Item[];
  op: { kind: 'move'; id: string; col: number; row: number } | { kind: 'compact' };
  expect: { mode: string; items: Item[] };
};
const fixtures = fixtureFile as unknown as { cases: Case[] };
const byId = (items: Item[]) => [...items].sort((a, b) => a.id.localeCompare(b.id));

describe('shared grid fixtures', () => {
  for (const c of fixtures.cases) {
    it(c.title, () => {
      const layout: Layout = { columns: c.columns, pageRows: c.pageRows, items: c.items };
      const sizesOf: SizesOf = (tile) => (c.sizes?.[tile] ?? []).map((s) => { const [w, h] = s.split('x').map(Number); return { w, h }; });
      const r = c.op.kind === 'compact' ? compact(layout) : move(layout, c.op.id, c.op.col, c.op.row, c.policy, sizesOf);
      expect(r.mode).toBe(c.expect.mode);
      expect(byId(r.layout.items)).toEqual(byId(c.expect.items));
      expect(invalid(r.layout)).toBeNull();
      // Undo is exact.
      expect(r.undo).toEqual(layout);
    });
  }
});

describe('engine properties', () => {
  const base: Layout = {
    columns: 4, pageRows: 4,
    items: [
      { id: 'a', tile: 'clock', w: 2, h: 2, col: 0, row: 0 },
      { id: 'b', tile: 'note', w: 2, h: 1, col: 2, row: 0 },
      { id: 'c', tile: 'clock', w: 1, h: 1, col: 0, row: 3 },
    ],
  };
  it('never leaves overlaps, whatever is dragged where', () => {
    for (const id of ['a', 'b', 'c'])
      for (let col = -1; col < 6; col++)
        for (let row = -1; row < 9; row++) {
          const r = move(base, id, col, row);
          expect(invalid(r.layout), `${id} to ${col},${row}`).toBeNull();
          expect(r.layout.items).toHaveLength(3);
        }
  });
  it('does not change its input', () => {
    const copy = JSON.parse(JSON.stringify(base));
    move(base, 'a', 2, 0);
    compact(base);
    expect(base).toEqual(copy);
  });
  it('adds at the first free place and refuses nothing it can fit', () => {
    const r = add(base, { id: 'd', tile: 'clock', w: 2, h: 2 });
    expect(r.layout.items.find((i) => i.id === 'd')).toMatchObject({ col: 2, row: 1 });
    expect(invalid(r.layout)).toBeNull();
  });
  it('removes a tile and undoes it exactly', () => {
    const r = remove(base, 'b');
    expect(r.layout.items).toHaveLength(2);
    expect(r.undo).toEqual(base);
  });
  it('measures the last used column', () => {
    expect(lastUsedColumn(base)).toBe(3);
    expect(lastUsedColumn({ ...base, items: [] })).toBe(-1);
  });
  it('an empty layout stays empty', () => {
    expect(compact({ ...base, items: [] }).layout.items).toEqual([]);
  });
});
