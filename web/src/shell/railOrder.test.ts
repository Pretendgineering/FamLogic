import { describe, expect, it } from 'vitest';
import { moveTo, orderIds, readRail, saveRail, withRailOrder } from './railOrder';
import type { Place } from './places';

const p = (id: string, rail: number, foot = false): Place => ({ id, label: id, icon: '', href: '#', rail, foot });
const all = [p('home', 1), p('chat', 2), p('map', 3), p('groups', 20, true)];

describe('left bar order', () => {
  it('uses the usual order when nothing is saved', () => {
    expect(orderIds(all.filter((x) => !x.foot), [])).toEqual(['home', 'chat', 'map']);
  });
  it('follows the saved order, puts new places last and ignores ones that are gone', () => {
    expect(orderIds(all.filter((x) => !x.foot), ['map', 'gone', 'home'])).toEqual(['map', 'home', 'chat']);
  });
  it('renumbers the rail and leaves the foot alone', () => {
    const r = withRailOrder(all, ['map', 'chat', 'home']);
    expect(r.find((x) => x.id === 'map')!.rail).toBe(1);
    expect(r.find((x) => x.id === 'home')!.rail).toBe(3);
    expect(r.find((x) => x.id === 'groups')!.rail).toBe(20);
  });
  it('moves one place and the others make way', () => {
    expect(moveTo(['a', 'b', 'c', 'd'], 'd', 1)).toEqual(['a', 'd', 'b', 'c']);
    expect(moveTo(['a', 'b', 'c'], 'a', 9)).toEqual(['b', 'c', 'a']);
  });
  it('reads a bad value as empty and saves and clears', () => {
    const m = new Map<string, string>();
    const s = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
    s.setItem('famlogic.rail', 'not json');
    expect(readRail(s)).toEqual([]);
    saveRail(s, ['b', 'a']);
    expect(readRail(s)).toEqual(['b', 'a']);
    saveRail(s, null);
    expect(readRail(s)).toEqual([]);
  });
});
