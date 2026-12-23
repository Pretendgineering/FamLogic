// How a camera tile on a shared screen lays out and times its pictures.

/** How many cameras a tile of this size shows at once: one in a small tile, two when wide, four when large. */
export function cameraCount(w: number, h: number): number {
  if (w >= 4 && h >= 4) return 4;
  if (w >= 4) return 2;
  return 1;
}

/** The seconds between pictures, never faster than the server's own limit allows a person to ask. */
export function cameraSeconds(setting: unknown): number {
  const n = Number(setting);
  return Number.isFinite(n) && n >= 5 ? Math.min(n, 300) : 10;
}
