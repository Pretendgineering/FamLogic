import { describe, expect, it } from 'vitest';
import type { Place } from '../api/client';
import { parseCoord, placeLine, stateLine, whereLine } from './words';

const now = new Date('2026-12-22T12:00:00Z');
const school: Place = { id: 'p', ownerId: 'm', shared: true, name: 'School', icon: '', color: 'blue', shape: 'circle', centre: { lat: 51.5, lng: -0.12 }, radiusM: 300, corners: [], address: '', canEdit: true, updatedAt: '' };

describe('map words', () => {
  it('never words an old position as now', () => {
    expect(stateLine({ state: 'live', at: '2026-12-22T11:59:00Z' }, now)).toBe('Sharing now');
    expect(stateLine({ state: 'recent', at: '2026-12-22T11:30:00Z' }, now)).toBe('Updated 30 minutes ago');
    expect(stateLine({ state: 'stale', at: '2026-12-22T08:00:00Z' }, now)).toBe('Last seen 4 hours ago');
    expect(stateLine({ state: 'paused', at: '' }, now)).toBe('Paused sharing');
    expect(stateLine({ state: 'unavailable', at: '' }, now)).toBe('No position yet');
  });
  it('names the place a shown position is inside, else the rounded point and how closely', () => {
    const at = (lat: number, lng: number, precision: 'exact' | 'approximate' | 'city') => ({ membershipId: 'm', state: 'live' as const, at: '', position: { lat, lng, accuracyM: 1, precision } });
    expect(whereLine(at(51.5005, -0.1201, 'exact'), [school])).toBe('At School');
    expect(whereLine(at(51.6, -0.12, 'approximate'), [school])).toBe('Near 51.600, -0.120, to about 1 km');
    expect(whereLine({ membershipId: 'm', state: 'paused', at: '' }, [school])).toBe('');
  });
  it('describes places and reads typed coordinates', () => {
    expect(placeLine(school)).toBe('Circle, 300 m, shared');
    expect(parseCoord('51,5', 90)).toBe(51.5);
    expect(parseCoord('95', 90)).toBeUndefined();
    expect(parseCoord('', 90)).toBeUndefined();
    expect(parseCoord('abc', 180)).toBeUndefined();
  });
});
