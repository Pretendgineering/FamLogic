import { expect, test } from 'vitest';
import { clear, deviceName, load, save, type Store } from './session';

function mem(): Store & { m: Map<string, string> } {
  const m = new Map<string, string>();
  return { m, getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
}

test('a saved session loads back, and clearing forgets it', () => {
  const s = mem();
  expect(load(s)).toBeNull();
  save(s, { token: 'fls_abc', deviceId: 'dev_1', accountId: 'acc_1' });
  expect(load(s)).toEqual({ token: 'fls_abc', deviceId: 'dev_1', accountId: 'acc_1' });
  clear(s);
  expect(load(s)).toBeNull();
});

test('damaged stored data is discarded rather than trusted', () => {
  const s = mem();
  s.setItem('famlogic.session', '{"token":""}');
  expect(load(s)).toBeNull();
  expect(s.m.size).toBe(0);
  s.setItem('famlogic.session', 'not json');
  expect(load(s)).toBeNull();
});

test('device names are readable', () => {
  expect(deviceName('Mozilla/5.0 (X11; Linux x86_64) Chrome/130 Safari/537')).toBe('Chrome on Linux');
  expect(deviceName('Mozilla/5.0 (iPhone; CPU iPhone OS 17) Safari/605')).toBe('Safari on iPhone or iPad');
  expect(deviceName('')).toBe('Browser');
});
