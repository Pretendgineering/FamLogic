import { describe, expect, it } from 'vitest';
import { plan, tileUrl, TILE } from './tiles';

describe('map pictures', () => {
  it('fills in the tile address', () => {
    expect(tileUrl('https://t.example/{z}/{x}/{y}.png', 3, 4, 5)).toBe('https://t.example/3/4/5.png');
  });
  it('puts a single point in the middle of the block at a close zoom', () => {
    const p = plan([{ lat: 10, lng: 20, label: 'Home' }])!;
    expect(p.zoom).toBe(16);
    expect(p.tiles).toHaveLength(9);
    expect(p.pins[0].left).toBeGreaterThanOrEqual(TILE);
    expect(p.pins[0].left).toBeLessThan(TILE * 2);
    expect(p.pins[0].top).toBeGreaterThanOrEqual(TILE);
    expect(p.pins[0].top).toBeLessThan(TILE * 2);
  });
  it('zooms out until every point is inside the block', () => {
    const p = plan([{ lat: 10, lng: 20, label: 'A' }, { lat: 10.5, lng: 20.5, label: 'B' }])!;
    expect(p.zoom).toBeLessThan(16);
    for (const pin of p.pins) {
      expect(pin.left).toBeGreaterThan(0);
      expect(pin.left).toBeLessThan(p.size);
      expect(pin.top).toBeGreaterThan(0);
      expect(pin.top).toBeLessThan(p.size);
    }
  });
  it('has nothing to show without points', () => {
    expect(plan([])).toBeNull();
  });
});
