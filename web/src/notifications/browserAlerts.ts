// Alerts while FamLogic is closed, in this browser. Off until the person turns it on, per browser. The browser's own
// push service (Google, Mozilla or Apple) carries each message; it sees when one is sent but not what it says,
// because the message is encrypted for this browser.
import type { Api } from '../api/client';

export type BrowserAlerts = 'unsupported' | 'insecure' | 'blocked' | 'off' | 'on';

export const WORDS = {
  title: 'Alerts when FamLogic is closed',
  about:
    'Off until you turn it on, and only for this browser. Your browser\u2019s maker (Google, Mozilla or Apple) passes the alerts on. It can see when one is sent, but not what it says.',
  unsupported: 'This browser cannot show alerts when FamLogic is closed.',
  insecure: 'Alerts when FamLogic is closed need a secure (https) connection to this server.',
  blocked: 'Alerts are blocked for this site. Allow notifications in the browser\u2019s site settings, then turn this on.',
  failed: 'Could not turn alerts on. Try again.',
} as const;

/** The server's public key arrives as base64url text; the browser wants bytes. */
export function keyBytes(text: string): Uint8Array {
  const pad = '='.repeat((4 - (text.length % 4)) % 4);
  const raw = atob((text + pad).replace(/-/g, '+').replace(/_/g, '/'));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

function env() {
  const w = globalThis as unknown as { isSecureContext?: boolean; Notification?: { permission: string; requestPermission(): Promise<string> }; PushManager?: unknown; navigator?: Navigator };
  return w;
}

export function check(): BrowserAlerts | 'ok' {
  const w = env();
  if (!w.navigator || !('serviceWorker' in w.navigator) || !w.PushManager || !w.Notification) return 'unsupported';
  if (!w.isSecureContext) return 'insecure';
  if (w.Notification.permission === 'denied') return 'blocked';
  return 'ok';
}

async function registration(): Promise<ServiceWorkerRegistration | undefined> {
  return navigator.serviceWorker.getRegistration('/');
}

/** What this browser is doing now. Looking never asks for permission and never registers anything. */
export async function current(): Promise<BrowserAlerts> {
  const c = check();
  if (c !== 'ok') return c;
  const reg = await registration();
  const sub = await reg?.pushManager.getSubscription();
  return sub ? 'on' : 'off';
}

/** Asks for permission (from a press of a button), subscribes and tells the server. */
export async function turnOn(api: Api): Promise<BrowserAlerts> {
  const c = check();
  if (c !== 'ok') return c;
  const w = env();
  if (w.Notification!.permission !== 'granted') {
    const asked = await w.Notification!.requestPermission();
    if (asked === 'denied') return 'blocked';
    if (asked !== 'granted') return 'off';
  }
  const reg = (await registration()) ?? (await navigator.serviceWorker.register('/sw.js', { scope: '/' }));
  await navigator.serviceWorker.ready;
  const key = (await api.pushKey()).publicKey;
  const sub = (await reg.pushManager.getSubscription()) ?? (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) as BufferSource }));
  const j = sub.toJSON() as { endpoint?: string; keys?: { p256dh?: string; auth?: string } };
  if (!j.endpoint || !j.keys?.p256dh || !j.keys?.auth) throw new Error('incomplete subscription');
  await api.subscribePush({ endpoint: j.endpoint, p256dh: j.keys.p256dh, auth: j.keys.auth });
  return 'on';
}

/** Stops alerts for this browser: the server forgets it, and so does the browser. */
export async function turnOff(api: Api): Promise<BrowserAlerts> {
  const reg = check() === 'ok' || check() === 'blocked' ? await registration() : undefined;
  const sub = await reg?.pushManager.getSubscription();
  await api.unsubscribePush();
  await sub?.unsubscribe();
  return 'off';
}
