// Interface mode and theme. Choosing either changes how things look and
// never what a person is allowed to do: permissions come from the server.
export type UiMode = 'standard' | 'easy';
export type Theme = 'light' | 'dark' | 'harbor';
export type Prefs = { mode: UiMode; theme: Theme };

export const defaultPrefs: Prefs = { mode: 'standard', theme: 'light' };
const key = 'famlogic.ui';

type Store = Pick<Storage, 'getItem' | 'setItem'>;
type Root = { dataset: Record<string, string | undefined> };

export function readPrefs(store: Store): Prefs {
  try {
    const v = JSON.parse(store.getItem(key) ?? '{}');
    return {
      mode: v.mode === 'easy' ? 'easy' : 'standard',
      theme: v.theme === 'dark' || v.theme === 'harbor' ? v.theme : 'light',
    };
  } catch {
    return { ...defaultPrefs };
  }
}

export function savePrefs(store: Store, p: Prefs): void {
  store.setItem(key, JSON.stringify(p));
}

export function applyPrefs(root: Root, p: Prefs): void {
  root.dataset.mode = p.mode;
  root.dataset.theme = p.theme;
}
