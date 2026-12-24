import { readFileSync } from 'node:fs';
import { describe, expect, it, vi, afterEach } from 'vitest';
import { WORDS, check, current, keyBytes, turnOff, turnOn } from './browserAlerts';
import type { Api } from '../api/client';

// The service worker is plain JavaScript in public/. Run it against a stand-in for its own scope.
function loadWorker() {
  const listeners: Record<string, (e: unknown) => void> = {};
  const shown: { title: string; opts: Record<string, unknown> }[] = [];
  const self = {
    addEventListener: (n: string, f: (e: unknown) => void) => (listeners[n] = f),
    registration: { showNotification: (title: string, opts: Record<string, unknown>) => { shown.push({ title, opts }); return Promise.resolve(); } },
    clients: { matchAll: () => Promise.resolve([]), openWindow: vi.fn(() => Promise.resolve()), claim: () => Promise.resolve() },
    skipWaiting: () => {},
  };
  new Function('self', readFileSync('public/sw.js', 'utf8'))(self);
  const push = (payload: unknown) => listeners.push({ data: { json: () => payload }, waitUntil: (p: Promise<unknown>) => p });
  return { push, shown, self, listeners };
}

describe('the service worker', () => {
  it('says only what the preview level sent', async () => {
    const w = loadWorker();
    w.push({ group: 'g1' });
    w.push({ group: 'g1', category: 'chat', ref: 'conv_1' });
    expect(w.shown[0].title).toBe('FamLogic');
    expect(w.shown[0].opts.body).toBe('You have a new alert.');
    expect(w.shown[1].opts.body).toBe('You have a new message.');
    expect(JSON.stringify(w.shown)).not.toMatch(/conv_1"?[^:]*body/);
  });

  it('shows an SOS as one, and keeps it on screen', () => {
    const w = loadWorker();
    w.push({ group: 'g1', category: 'sos', ref: 'sos_1' });
    expect(w.shown[0].title).toBe('SOS');
    expect(w.shown[0].opts.body).toBe('Someone you watch over needs help.');
    expect(w.shown[0].opts.requireInteraction).toBe(true);
  });

  it('shows a second message in the same chat in place of the first', () => {
    const w = loadWorker();
    w.push({ group: 'g1', category: 'chat', ref: 'conv_1' });
    w.push({ group: 'g1', category: 'chat', ref: 'conv_1' });
    w.push({ group: 'g1', category: 'chat', ref: 'conv_2' });
    expect(w.shown[0].opts.tag).toBe(w.shown[1].opts.tag);
    expect(w.shown[1].opts.tag).not.toBe(w.shown[2].opts.tag);
  });

  it('shows something even when the message cannot be read', () => {
    const w = loadWorker();
    w.listeners.push({ data: { json: () => { throw new Error('bad'); } }, waitUntil: (p: Promise<unknown>) => p });
    expect(w.shown[0].opts.body).toBe('You have a new alert.');
  });

  it('every line is a sentence', () => {
    const src = readFileSync('public/sw.js', 'utf8');
    const words = src.slice(src.indexOf('const WORDS'), src.indexOf('};', src.indexOf('const WORDS')));
    for (const m of words.matchAll(/^\s+\w+: '([^']+)',$/gm)) expect(m[1]).toMatch(/^[A-Z].*\.$/);
    for (const t of [WORDS.about, WORDS.unsupported, WORDS.insecure, WORDS.blocked, WORDS.failed]) expect(t).toMatch(/^[A-Z].*\.$/);
  });
});

describe('the browser side', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('turns a base64url key into bytes', () => {
    expect(Array.from(keyBytes('AQID'))).toEqual([1, 2, 3]);
    expect(Array.from(keyBytes('-_8'))).toEqual([251, 255]);
  });

  it('is off, and asks for nothing, when the browser cannot do it', async () => {
    vi.stubGlobal('navigator', {});
    expect(check()).toBe('unsupported');
    expect(await current()).toBe('unsupported');
    vi.stubGlobal('navigator', { serviceWorker: {} });
    vi.stubGlobal('PushManager', {});
    vi.stubGlobal('Notification', { permission: 'default', requestPermission: vi.fn() });
    vi.stubGlobal('isSecureContext', false);
    expect(check()).toBe('insecure');
    vi.stubGlobal('isSecureContext', true);
    vi.stubGlobal('Notification', { permission: 'denied', requestPermission: vi.fn() });
    expect(check()).toBe('blocked');
  });

  function world(permission: string, ask: string) {
    const sub = { toJSON: () => ({ endpoint: 'https://push.example.test/x', keys: { p256dh: 'p', auth: 'a' } }), unsubscribe: vi.fn(() => Promise.resolve(true)) };
    let current: typeof sub | null = null;
    const pushManager = { getSubscription: () => Promise.resolve(current), subscribe: vi.fn(() => { current = sub; return Promise.resolve(sub); }) };
    const reg = { pushManager };
    const register = vi.fn(() => Promise.resolve(reg));
    const request = vi.fn(() => Promise.resolve(ask));
    vi.stubGlobal('navigator', { serviceWorker: { getRegistration: () => Promise.resolve(register.mock.calls.length ? reg : undefined), register, ready: Promise.resolve(reg) } });
    vi.stubGlobal('PushManager', {});
    vi.stubGlobal('Notification', { permission, requestPermission: request });
    vi.stubGlobal('isSecureContext', true);
    const api = { pushKey: vi.fn(() => Promise.resolve({ publicKey: 'AQID' })), subscribePush: vi.fn(() => Promise.resolve()), unsubscribePush: vi.fn(() => Promise.resolve()) } as unknown as Api;
    return { api, register, request, pushManager, sub };
  }

  it('asks once, subscribes, tells the server, and can be turned off again', async () => {
    const w = world('default', 'granted');
    expect(await current()).toBe('off');
    expect(w.register).not.toHaveBeenCalled(); // looking registers nothing
    expect(await turnOn(w.api)).toBe('on');
    expect(w.request).toHaveBeenCalledTimes(1);
    expect(w.api.subscribePush).toHaveBeenCalledWith({ endpoint: 'https://push.example.test/x', p256dh: 'p', auth: 'a' });
    expect(await current()).toBe('on');
    expect(await turnOff(w.api)).toBe('off');
    expect(w.api.unsubscribePush).toHaveBeenCalled();
    expect(w.sub.unsubscribe).toHaveBeenCalled();
  });

  it('does nothing when the person says no', async () => {
    const w = world('default', 'denied');
    expect(await turnOn(w.api)).toBe('blocked');
    expect(w.api.subscribePush).not.toHaveBeenCalled();
    expect(w.register).not.toHaveBeenCalled();
    const w2 = world('default', 'default');
    expect(await turnOn(w2.api)).toBe('off');
    expect(w2.api.subscribePush).not.toHaveBeenCalled();
  });
});
