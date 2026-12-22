import { describe, expect, it } from 'vitest';
import { isScreenRoute, pageIndex, readWaiting } from './screen';

describe('screen helpers', () => {
  it('knows its own address', () => {
    expect(isScreenRoute('#/screen')).toBe(true);
    expect(isScreenRoute('#/guest/abc')).toBe(false);
  });
  it('a pinned page beats rotation, rotation turns on its seconds', () => {
    expect(pageIndex(3, 2, true, 10, 99)).toBe(2);
    expect(pageIndex(3, -1, true, 10, 0)).toBe(0);
    expect(pageIndex(3, -1, true, 10, 10)).toBe(1);
    expect(pageIndex(3, -1, true, 10, 35)).toBe(0);
    expect(pageIndex(3, -1, false, 10, 35)).toBe(0);
    expect(pageIndex(0, -1, true, 10, 35)).toBe(0);
  });
  it('a kept code is forgotten once it has expired', () => {
    const w = { id: 'a', code: '1234 5678', secret: 's', expiresAt: '2026-12-22T10:00:00Z' };
    const store = { getItem: () => JSON.stringify(w) };
    expect(readWaiting(store, new Date('2026-12-22T09:59:00Z'))?.id).toBe('a');
    expect(readWaiting(store, new Date('2026-12-22T10:01:00Z'))).toBeNull();
  });
});
