import { describe, expect, it } from 'vitest';
import { placeStarter } from './starters';
import { invalid } from './grid';

describe('starter placement', () => {
  it('lays tiles out without overlap on every column count', () => {
    for (const [cols, rows] of [[4, 6], [6, 5], [8, 4]]) {
      const l = placeStarter(cols, rows, [
        { tile: 'group.summary', size: '2x1' }, { tile: 'clock', size: '2x1' }, { tile: 'clock', size: '2x2' }, { tile: 'note', size: '4x2' },
      ]);
      expect(invalid(l)).toBeNull();
      expect(l.items).toHaveLength(4);
    }
  });
  it('gives repeated tiles their own ids', () => {
    const l = placeStarter(4, 6, [{ tile: 'clock', size: '1x1' }, { tile: 'clock', size: '1x1' }]);
    expect(l.items.map((i) => i.id)).toEqual(['clock-1', 'clock-2']);
  });
  it('Blank is an empty layout, not a missing one', () => {
    const l = placeStarter(4, 6, []);
    expect(l.items).toEqual([]);
    expect(l.columns).toBe(4);
  });
  it('narrows a tile that is wider than the screen', () => {
    const l = placeStarter(2, 6, [{ tile: 'note', size: '4x2' }]);
    expect(l.items[0].w).toBe(2);
    expect(invalid(l)).toBeNull();
  });
});
