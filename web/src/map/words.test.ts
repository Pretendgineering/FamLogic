import { describe, expect, it } from 'vitest';
import type { Place } from '../api/client';
import { batteryLine, historyKeepChoices, historyLine, parseCoord, placeLine, stateLine, whereLine } from './words';

const now = new Date('2026-12-22T12:00:00Z');
const HOME = { lat: 51.5, lng: -0.12 };
const school: Place = { id: 'p', ownerId: 'm', shared: true, name: 'School', icon: '', color: 'blue', shape: 'circle', centre: HOME, radiusM: 300, corners: [], address: '', canEdit: true, updatedAt: '' };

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
    expect(whereLine(at(HOME.lat + 0.0005, HOME.lng, 'exact'), [school])).toBe('At School');
    expect(whereLine(at(HOME.lat + 0.1, HOME.lng, 'approximate'), [school])).toBe(`Near ${(HOME.lat + 0.1).toFixed(3)}, ${HOME.lng.toFixed(3)}, to about 1 km`);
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

describe('battery and status lines', () => {
  it('says nothing unless the person chose to share battery', () => {
    expect(batteryLine({})).toBe('');
    expect(batteryLine({ battery: { percent: 42, charging: false } })).toBe('Battery 42%');
    expect(batteryLine({ battery: { percent: 8, charging: true } })).toBe('Battery 8%, charging');
  });
  it('shows a status as the whole of the where line', () => {
    expect(whereLine({ membershipId: 'm', state: 'live', at: '', status: 'At school' }, [])).toBe('At school');
  });
});

describe('history words', () => {
  it('offers a few keep periods and an open-ended one', () => {
    expect(historyKeepChoices.map((c) => c.days)).toEqual([7, 30, 90, 365, 0]);
  });
  it('words a point at the precision it was shared at', () => {
    expect(historyLine({ at: '2026-12-22T08:15:00Z', lat: 10.5, lng: 20.25, precision: 'exact' })).toBe(`08:15 UTC, ${(10.5).toFixed(5)}, ${(20.25).toFixed(5)} (exact)`);
    expect(historyLine({ at: '2026-12-22T08:15:00Z', lat: 10.5, lng: 20.25, precision: 'city' })).toBe(`08:15 UTC, ${(10.5).toFixed(1)}, ${(20.25).toFixed(1)} (town only)`);
  });
});
