// Interface mode, colour theme and light or dark scheme. Choosing any of them
// changes how things look and never what a person is allowed to do:
// permissions come from the server.
export type UiMode = 'standard' | 'easy';
export type Scheme = 'system' | 'light' | 'dark';
export const themeIds = [
  'dracula', 'forest', 'ocean', 'paper', 'noir', 'orange', 'chill', 'nightshift', 'gamer', 'couch', 'contrast', 'hannah',
] as const;
export type ThemeId = (typeof themeIds)[number];
export type Prefs = { mode: UiMode; theme: ThemeId; scheme: Scheme };

export const defaultPrefs: Prefs = { mode: 'standard', theme: 'dracula', scheme: 'system' };
const key = 'famlogic.ui';

type Store = Pick<Storage, 'getItem' | 'setItem'>;
type Root = { dataset: Record<string, string | undefined> };

export function readPrefs(store: Store): Prefs {
  try {
    const v = JSON.parse(store.getItem(key) ?? '{}');
    return {
      mode: v.mode === 'easy' ? 'easy' : 'standard',
      // An unknown id falls back to the default, never to a guess.
      theme: (themeIds as readonly string[]).includes(v.theme) ? v.theme : 'dracula',
      scheme: v.scheme === 'light' || v.scheme === 'dark' ? v.scheme : 'system',
    };
  } catch {
    return { ...defaultPrefs };
  }
}

export function savePrefs(store: Store, p: Prefs): void {
  store.setItem(key, JSON.stringify(p));
}

export function applyPrefs(root: Root, p: Prefs, prefersDark = false): void {
  root.dataset.mode = p.mode;
  root.dataset.theme = p.theme;
  root.dataset.scheme = p.scheme === 'system' ? (prefersDark ? 'dark' : 'light') : p.scheme;
}
