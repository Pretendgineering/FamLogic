// The signed-in session lives in this browser only. The token is the
// credential, so it is kept in local storage and never logged or put in a URL.
const KEY = 'famlogic.session';

export interface Stored {
  token: string;
  deviceId: string;
  accountId: string;
}

export interface Store {
  getItem(k: string): string | null;
  setItem(k: string, v: string): void;
  removeItem(k: string): void;
}

export function load(store: Store): Stored | null {
  const raw = store.getItem(KEY);
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as Partial<Stored>;
    if (typeof v.token === 'string' && v.token && typeof v.deviceId === 'string' && typeof v.accountId === 'string') {
      return { token: v.token, deviceId: v.deviceId, accountId: v.accountId };
    }
  } catch {
    /* fall through */
  }
  store.removeItem(KEY);
  return null;
}

export function save(store: Store, s: Stored): void {
  store.setItem(KEY, JSON.stringify(s));
}

export function clear(store: Store): void {
  store.removeItem(KEY);
}

/** A readable name for this browser, shown in the device list. */
export function deviceName(ua: string): string {
  const browser = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Browser';
  const os = /iPhone|iPad/.test(ua) ? 'iPhone or iPad' : /Android/.test(ua) ? 'Android' : /Mac OS X/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : '';
  return os ? `${browser} on ${os}` : browser;
}
