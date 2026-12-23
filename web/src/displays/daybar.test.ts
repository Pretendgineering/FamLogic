import { describe, expect, it } from 'vitest';
import { activeBlock, inkFor, minuteIn, segments } from './daybar';

const school = [
  { start: 7 * 60, end: 9 * 60, label: 'Morning', emoji: 'S', color: '#ffd166' },
  { start: 22 * 60, end: 6 * 60, label: 'Sleep', color: '#1d3557' },
];

describe('day bar', () => {
  it('draws an overnight block at both ends of the day', () => {
    const s = segments(school);
    expect(s).toHaveLength(3);
    expect(s[0]).toMatchObject({ label: 'Morning', emoji: 'S', });
    expect(s[0].left).toBeCloseTo(29.17, 2);
    expect(s[1].left).toBeCloseTo(91.67, 1);
    expect(s[1].left + s[1].width).toBeCloseTo(100, 5);
    expect(s[2]).toMatchObject({ left: 0, label: 'Sleep' });
    expect(s[2].width).toBeCloseTo(25, 5);
  });
  it('gives a block with no colour a neutral one, and readable ink', () => {
    expect(segments([{ start: 0, end: 60, label: 'x' }])[0].color).toBe('#888888');
    expect(inkFor('#ffd166')).toBe('#000000');
    expect(inkFor('#1d3557')).toBe('#ffffff');
  });
  it('finds the block that holds a minute, across midnight, and none in a gap', () => {
    expect(activeBlock(school, 8 * 60)?.label).toBe('Morning');
    expect(activeBlock(school, 23 * 60)?.label).toBe('Sleep');
    expect(activeBlock(school, 3 * 60)?.label).toBe('Sleep');
    expect(activeBlock(school, 12 * 60)).toBeNull();
  });
  it('reads the minute in the timeline zone, not the device zone', () => {
    const at = new Date('2026-12-23T12:30:00Z');
    expect(minuteIn('UTC', at)).toBe(12 * 60 + 30);
    expect(minuteIn('Asia/Tokyo', at)).toBe(21 * 60 + 30);
  });
});
