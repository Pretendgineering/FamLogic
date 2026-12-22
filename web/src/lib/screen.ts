// A shared screen opens at https://server/#/screen. It keeps its own token and
// is never signed in as a person.
export const screenRoute = '#/screen';
export const isScreenRoute = (hash: string) => hash === screenRoute || hash.startsWith(screenRoute + '?');

const TOKEN = 'famlogic.screen.token';
const PAIRING = 'famlogic.screen.pairing';

export type Waiting = { id: string; code: string; secret: string; expiresAt: string };

export const readToken = (s: Pick<Storage, 'getItem'>) => s.getItem(TOKEN);
export const saveToken = (s: Pick<Storage, 'setItem'>, t: string) => s.setItem(TOKEN, t);
export const clearToken = (s: Pick<Storage, 'removeItem'>) => s.removeItem(TOKEN);

export function readWaiting(s: Pick<Storage, 'getItem'>, now: Date): Waiting | null {
  try {
    const w = JSON.parse(s.getItem(PAIRING) ?? 'null') as Waiting | null;
    return w && new Date(w.expiresAt) > now ? w : null;
  } catch {
    return null;
  }
}
export const saveWaiting = (s: Pick<Storage, 'setItem'>, w: Waiting) => s.setItem(PAIRING, JSON.stringify(w));
export const clearWaiting = (s: Pick<Storage, 'removeItem'>) => s.removeItem(PAIRING);

/** The page to show now: a matching time rule pins it, otherwise rotation or the first page. */
export function pageIndex(count: number, pinned: number, rotating: boolean, seconds: number, elapsedSeconds: number): number {
  if (count <= 0) return 0;
  if (pinned >= 0) return pinned;
  if (!rotating || seconds <= 0) return 0;
  return Math.floor(elapsedSeconds / seconds) % count;
}
