// Which map pictures to show for a handful of points, and where each point sits on them. Web
// Mercator, 256-pixel tiles, a 3 by 3 block centred on the points. Pure maths, no network.

export interface Pt {
  lat: number;
  lng: number;
  label: string;
}

export const TILE = 256;
const MAX_LAT = 85.0511;

function px(lat: number, lng: number, z: number): { x: number; y: number } {
  const la = Math.max(-MAX_LAT, Math.min(MAX_LAT, lat));
  const n = 2 ** z;
  const x = ((lng + 180) / 360) * n * TILE;
  const s = Math.sin((la * Math.PI) / 180);
  const y = (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * n * TILE;
  return { x, y };
}

export interface Plan {
  zoom: number;
  tiles: { x: number; y: number; left: number; top: number }[];
  pins: { left: number; top: number; label: string }[];
  size: number;
}

/** A 3 by 3 block of tiles with the points on it. The highest zoom that keeps every point inside the block. */
export function plan(points: Pt[]): Plan | null {
  if (points.length === 0) return null;
  let zoom = 3;
  for (let z = 16; z >= 3; z--) {
    const p = points.map((q) => px(q.lat, q.lng, z));
    const w = Math.max(...p.map((a) => a.x)) - Math.min(...p.map((a) => a.x));
    const h = Math.max(...p.map((a) => a.y)) - Math.min(...p.map((a) => a.y));
    if (Math.max(w, h) <= TILE * 1.5) {
      zoom = z;
      break;
    }
  }
  const p = points.map((q) => px(q.lat, q.lng, zoom));
  const cx = (Math.max(...p.map((a) => a.x)) + Math.min(...p.map((a) => a.x))) / 2;
  const cy = (Math.max(...p.map((a) => a.y)) + Math.min(...p.map((a) => a.y))) / 2;
  const n = 2 ** zoom;
  const tx = Math.floor(cx / TILE);
  const ty = Math.floor(cy / TILE);
  const tiles: Plan['tiles'] = [];
  for (let dy = -1; dy <= 1; dy++) {
    for (let dx = -1; dx <= 1; dx++) {
      const y = ty + dy;
      if (y < 0 || y >= n) continue;
      tiles.push({ x: (((tx + dx) % n) + n) % n, y, left: (dx + 1) * TILE, top: (dy + 1) * TILE });
    }
  }
  const originX = (tx - 1) * TILE;
  const originY = (ty - 1) * TILE;
  const pins = points.map((q, i) => ({ left: p[i].x - originX, top: p[i].y - originY, label: q.label }));
  return { zoom, tiles, pins, size: TILE * 3 };
}

/** The tile address with its numbers filled in. */
export function tileUrl(template: string, z: number, x: number, y: number): string {
  return template.replace('{z}', String(z)).replace('{x}', String(x)).replace('{y}', String(y));
}
