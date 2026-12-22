import { describe, expect, it } from 'vitest';
import { previewBox, showsAt, sizeWords, sorted } from './gallery';

describe('tile gallery', () => {
  it('sizes a preview on the device grid', () => {
    expect(previewBox('2x1', 4, 12)).toEqual({ w: 6, h: 3 });
    expect(previewBox('2x1', 8, 12)).toEqual({ w: 3, h: 1.5 });
    expect(previewBox('4x2', 4, 12)).toEqual({ w: 12, h: 6 });
  });
  it('says what a size shows', () => {
    const t = { id: 'clock', label: 'Clock', sizes: ['1x1'], essential: { '1x1': 'The time' } };
    expect(showsAt(t, '1x1')).toBe('The time');
    expect(showsAt(t, '2x2')).toBe('Clock');
    expect(sizeWords('2x1')).toBe('2 by 1');
  });
  it('lists tiles by name', () => {
    expect(sorted([{ id: 'b', label: 'meals', sizes: [] }, { id: 'a', label: 'Clock', sizes: [] }]).map((t) => t.id)).toEqual(['a', 'b']);
  });
});
