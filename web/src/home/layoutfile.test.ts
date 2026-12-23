import { describe, expect, it } from 'vitest';
import { place, readFile, toFile, type CatalogTile } from './layoutfile';
import type { Layout } from './grid';

const catalog: CatalogTile[] = [{ id: 'clock', sizes: ['1x1', '2x1', '2x2'] }, { id: 'checklists', sizes: ['2x2'] }, { id: 'camera.mine', sizes: ['2x2'] }, { id: 'note', sizes: ['2x1', '2x2'] }];
const mine: Layout = {
  columns: 4,
  pageRows: 6,
  pageNames: ['Morning', 'Evening'],
  pageRules: { mode: 'automatic', rules: [] },
  items: [
    { id: 'a', tile: 'clock', w: 2, h: 1, col: 0, row: 0, settings: { hour24: true } },
    { id: 'b', tile: 'checklists', w: 2, h: 2, col: 2, row: 0, settings: { list: 'secret-list-id', source: { mode: 'groups', groups: ['g1'] } } },
    { id: 'c', tile: 'note', w: 2, h: 2, col: 0, row: 6, settings: { text: 'Pin is 1234', notice: 'n1' } },
  ],
};
const ids = (t: string, n: number) => `${t}-new${n}`;

describe('layout file', () => {
  it('writes structure only, never private targets, words, groups or rules', () => {
    const text = JSON.stringify(toFile(mine));
    expect(text).not.toContain('secret-list-id');
    expect(text).not.toContain('1234');
    expect(text).not.toContain('g1');
    expect(text).not.toContain('pageRules');
    const f = toFile(mine);
    expect(f.pages).toHaveLength(2);
    expect(f.pages[0].name).toBe('Morning');
    expect(f.pages[0].items[0].settings).toEqual({ hour24: true });
    expect(f.pages[1].items[0].row).toBe(0);
  });
  it('can write one page', () => {
    const f = toFile(mine, 1);
    expect(f.pages).toHaveLength(1);
    expect(f.pages[0].items.map((i) => i.tile)).toEqual(['note']);
  });
  it('reads what it wrote and refuses anything else in words', () => {
    const back = readFile(JSON.stringify(toFile(mine)));
    expect('file' in back && back.file.pages).toHaveLength(2);
    expect(readFile('nope')).toEqual({ error: 'This is not a FamLogic layout file.' });
    expect(readFile('{"format":"other"}')).toEqual({ error: 'This is not a FamLogic layout file.' });
    expect(readFile(JSON.stringify({ ...toFile(mine), version: 9 }))).toEqual({ error: 'This layout file is from a newer version of FamLogic.' });
    expect(readFile(JSON.stringify({ ...toFile(mine), pages: [{ items: [{ tile: 'clock', w: 9, h: 1, col: 0, row: 0 }] }] }))).toEqual({ error: 'This layout file cannot be read.' });
  });
  it('drops private settings even if a hand-made file carries them', () => {
    const r = readFile(JSON.stringify({ format: 'famlogic-home-layout', version: 1, columns: 4, pageRows: 6, pages: [{ items: [{ tile: 'note', w: 2, h: 1, col: 0, row: 0, settings: { text: 'x', notice: 'y', keep: 1 } }] }] }));
    expect('file' in r && r.file.pages[0].items[0].settings).toEqual({ keep: 1 });
  });
  it('adds pages after the existing ones and changes nothing that is there', () => {
    const file = toFile(mine);
    const { layout, preview } = place(mine, file, catalog, ids);
    expect(layout.items.slice(0, 3)).toEqual(mine.items);
    expect(layout.items).toHaveLength(6);
    expect(layout.items[3].row).toBe(12);
    expect(layout.items[5].row).toBe(18);
    expect(layout.pageNames).toEqual(['Morning', 'Evening', 'Morning', 'Evening']);
    expect(layout.pageRules).toEqual(mine.pageRules);
    expect(preview).toMatchObject({ pages: 2, tiles: 3, needChoosing: 2 });
    expect(new Set(layout.items.map((i) => i.id)).size).toBe(6);
  });
  it('leaves out what it cannot place and says so', () => {
    const wide = { ...toFile(mine), columns: 6, pages: [{ items: [{ tile: 'clock', w: 2, h: 1, col: 5, row: 0 }, { tile: 'mystery', w: 1, h: 1, col: 0, row: 0 }, { tile: 'clock', w: 1, h: 1, col: 0, row: 1 }, { tile: 'note', w: 1, h: 1, col: 0, row: 2 }] }] };
    const { layout, preview } = place(mine, wide, catalog, ids);
    expect(layout.items).toHaveLength(4);
    expect(preview.tiles).toBe(1);
    expect(preview.skipped).toHaveLength(3);
  });
  it('stops at twenty pages', () => {
    const many: Layout = { ...mine, items: [], pageNames: undefined };
    const file = { ...toFile(mine), pages: Array.from({ length: 20 }, () => ({ items: [{ tile: 'clock', w: 1, h: 1, col: 0, row: 0 }] })) };
    const r = place(many, file, catalog, ids);
    expect(r.preview.pages).toBe(19);
    expect(r.preview.skipped).toContain('Pages past the limit of 20');
  });
});
