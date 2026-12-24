// Plain words for the Map: how fresh a position is, how closely someone is seen, and a place's shape.
// An old position is never worded as where someone is now.

import { distanceWords } from '../safety/words';
import type { LocationPerson, Place } from '../api/client';
import { ago } from '../server/format';

export const precisionWords: Record<string, string> = { exact: 'exactly', approximate: 'to about 1 km', city: 'to about 11 km' };

export function stateLine(p: Pick<LocationPerson, 'state' | 'at'>, now: Date = new Date()): string {
  switch (p.state) {
    case 'live':
      return 'Sharing now';
    case 'recent':
      return `Updated ${ago(p.at, now)}`;
    case 'stale':
      return `Last seen ${ago(p.at, now)}`;
    case 'paused':
      return 'Paused sharing';
    default:
      return 'No position yet';
  }
}

/** A position in words, until a map shows it: the nearest saved place or the rounded point. */
export function whereLine(p: LocationPerson, places: Place[]): string {
  const pos = p.position;
  if (!pos) return p.status ?? '';
  const near = places.find((pl) => within(pl, pos.lat, pos.lng));
  if (near) return `At ${near.name}`;
  return `Near ${pos.lat.toFixed(3)}, ${pos.lng.toFixed(3)}, ${precisionWords[pos.precision] ?? pos.precision}`;
}

function within(pl: Place, lat: number, lng: number): boolean {
  if (pl.shape === 'circle') {
    const r = 6371000;
    const rad = Math.PI / 180;
    const dLat = (lat - pl.centre.lat) * rad;
    const dLng = (lng - pl.centre.lng) * rad;
    const h = Math.sin(dLat / 2) ** 2 + Math.cos(pl.centre.lat * rad) * Math.cos(lat * rad) * Math.sin(dLng / 2) ** 2;
    return 2 * r * Math.asin(Math.sqrt(h)) <= pl.radiusM;
  }
  let inside = false;
  const c = pl.corners;
  for (let i = 0, j = c.length - 1; i < c.length; j = i++) {
    if (c[i].lat > lat !== c[j].lat > lat && lng < ((c[j].lng - c[i].lng) * (lat - c[i].lat)) / (c[j].lat - c[i].lat) + c[i].lng) inside = !inside;
  }
  return inside;
}

export function placeLine(pl: Place): string {
  return pl.shape === 'circle' ? `Circle, ${pl.radiusM} m${pl.shared ? ', shared' : ', only you'}` : `Area with ${pl.corners.length} corners${pl.shared ? ', shared' : ', only you'}`;
}

/** Parses a coordinate typed by a person. */
export function parseCoord(v: string, max: number): number | undefined {
  const n = Number(v.trim().replace(',', '.'));
  return v.trim() !== '' && Number.isFinite(n) && Math.abs(n) <= max ? n : undefined;
}

/** Battery as a reader sees it: only when its owner chose to share it. */
export function batteryLine(p: Pick<LocationPerson, 'battery'>): string {
  const b = p.battery;
  if (!b) return '';
  return `Battery ${b.percent}%${b.charging ? ', charging' : ''}`;
}

/** The retention choices for my own detailed history. 0 is kept until I delete it. */
export const historyKeepChoices: { days: number; label: string }[] = [
  { days: 7, label: '7 days' },
  { days: 30, label: '30 days' },
  { days: 90, label: '90 days' },
  { days: 365, label: 'A year' },
  { days: 0, label: 'Until I delete it' },
];

const historyPrecisionWords: Record<string, string> = { exact: 'exact', approximate: 'approximate', city: 'town only' };

/** One replayed point as a line of words. Coordinates are shown at the precision they were shared at. */
export function historyLine(p: { at: string; lat: number; lng: number; precision: string }): string {
  const t = new Date(p.at).toISOString().slice(11, 16);
  const places = p.precision === 'exact' ? 5 : p.precision === 'approximate' ? 3 : 1;
  return `${t} UTC, ${p.lat.toFixed(places)}, ${p.lng.toFixed(places)} (${historyPrecisionWords[p.precision] ?? p.precision})`;
}

/** One stay at a saved place: "08:02 to 08:40 UTC, Home (38 minutes)", or "08:02 UTC, Home, still there". */
export function visitLine(v: { placeName: string; arrivedAt: string; leftAt: string; minutes: number }): string {
  const from = new Date(v.arrivedAt).toISOString().slice(11, 16);
  if (!v.leftAt) return `${from} UTC, ${v.placeName}, still there`;
  const to = new Date(v.leftAt).toISOString().slice(11, 16);
  return `${from} to ${to} UTC, ${v.placeName} (${v.minutes} ${v.minutes === 1 ? 'minute' : 'minutes'})`;
}

/** One line for a day in the History calendar: the day, readings, how far, stays and time at saved places. */
export function dayLine(d: { day: string; points: number; distanceM: number; stays: number; placeMinutes: number }, locale = 'en'): string {
  const day = new Date(`${d.day}T00:00:00Z`).toLocaleDateString(locale, { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC' });
  const parts = [`${d.points} ${d.points === 1 ? 'reading' : 'readings'}`];
  if (d.distanceM > 0) parts.push(distanceWords(d.distanceM, locale));
  if (d.stays > 0) {
    const h = Math.floor(d.placeMinutes / 60);
    const m = d.placeMinutes % 60;
    const time = h > 0 ? `${h} h ${m} min` : `${m} min`;
    parts.push(`${d.stays} ${d.stays === 1 ? 'stay' : 'stays'}, ${time} at saved places`);
  }
  return `${day}: ${parts.join(', ')}`;
}
