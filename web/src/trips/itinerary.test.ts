import { describe, expect, it } from 'vitest';
import type { TripStop } from '../api/client';
import { groupByDay, moveStop, nudgeStop, tripDays } from './itinerary';

const stop = (id: string, day: string, position: number): TripStop => ({ id, revision: 1, tripId: 't', day, position, kind: 'activity', title: id, place: '', start: '', end: '', notes: '' });
const list = [stop('a', '2027-03-01', 0), stop('b', '2027-03-01', 1), stop('c', '2027-03-02', 2), stop('d', '', 3)];

describe('itinerary', () => {
  it('groups by day with unscheduled last', () => {
    expect(groupByDay(list).map((g) => [g.day, g.stops.map((s) => s.id)])).toEqual([['2027-03-01', ['a', 'b']], ['2027-03-02', ['c']], ['', ['d']]]);
  });
  it('lists every day of a dated trip', () => {
    expect(tripDays('2027-02-27', '2027-03-02')).toEqual(['2027-02-27', '2027-02-28', '2027-03-01', '2027-03-02']);
    expect(tripDays('', '')).toEqual([]);
  });
  it('moves a stop before another, on that stop\'s day', () => {
    expect(moveStop(list, 'c', '2027-03-01', 'b')).toEqual([{ id: 'a', day: '2027-03-01' }, { id: 'c', day: '2027-03-01' }, { id: 'b', day: '2027-03-01' }, { id: 'd', day: '' }]);
  });
  it('drops on an empty day after the earlier days and before the later ones', () => {
    expect(moveStop(list, 'a', '2027-03-03', '').map((p) => p.id)).toEqual(['b', 'c', 'a', 'd']);
    expect(moveStop(list, 'd', '2027-03-01', '').map((p) => `${p.id}@${p.day}`)).toEqual(['a@2027-03-01', 'b@2027-03-01', 'd@2027-03-01', 'c@2027-03-02']);
  });
  it('unschedules a stop by dropping it on the unscheduled part', () => {
    expect(moveStop(list, 'a', '', '').map((p) => `${p.id}@${p.day}`)).toEqual(['b@2027-03-01', 'c@2027-03-02', 'd@', 'a@']);
  });
  it('nudges within a day and across the edge of one', () => {
    expect(nudgeStop(list, 'b', 'up')!.map((p) => p.id)).toEqual(['b', 'a', 'c', 'd']);
    expect(nudgeStop(list, 'a', 'up')).toBeNull();
    expect(nudgeStop(list, 'b', 'down')!.map((p) => `${p.id}@${p.day}`)).toEqual(['a@2027-03-01', 'b@2027-03-02', 'c@2027-03-02', 'd@']);
    expect(nudgeStop(list, 'c', 'up')!.map((p) => `${p.id}@${p.day}`)).toEqual(['a@2027-03-01', 'b@2027-03-01', 'c@2027-03-01', 'd@']);
  });
});
