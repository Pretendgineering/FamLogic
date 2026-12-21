import { expect, test } from 'vitest';
import { memoryStorage, NeedsConnection, Outbox, sealedStorage, type Command } from './outbox';

let n = 0;
const ids = () => `req_${++n}`;
let t = 0;
const clock = () => new Date(Date.UTC(2026, 11, 21, 12, 0, t++));
const make = (s = memoryStorage()) => new Outbox(s, ids, clock);
const chore = { kind: 'chores.complete', groupId: 'g1', recordId: 'r1', expectedRevision: 3, payload: { done: true } };

test('changes that need a connection are refused with a plain message', async () => {
  const o = make();
  await expect(o.enqueue({ kind: 'grant.change', groupId: 'g1', payload: {} })).rejects.toBeInstanceOf(NeedsConnection);
  await expect(o.enqueue({ kind: 'reward.spend', groupId: 'g1', payload: {} })).rejects.toThrow(/needs a connection/);
  expect(await o.pendingCount()).toBe(0);
});

test('queued changes are sent oldest first, once, each with its own requestId', async () => {
  const o = make();
  const a = await o.enqueue(chore);
  const b = await o.enqueue({ ...chore, recordId: 'r2' });
  const sentIds: string[] = [];
  const res = await o.flush(async (c) => {
    sentIds.push(c.requestId);
    return { ok: true };
  });
  expect(sentIds).toEqual([a, b]);
  expect(res).toEqual({ sent: 2, rejected: 0, stoppedOffline: false });
  expect(await o.pendingCount()).toBe(0);
});

test('a lost connection keeps everything and the retry uses the same requestId', async () => {
  const o = make();
  const id = await o.enqueue(chore);
  await o.enqueue({ ...chore, recordId: 'r2' });
  const first = await o.flush(async () => ({ ok: false, retry: true }));
  expect(first).toEqual({ sent: 0, rejected: 0, stoppedOffline: true });
  expect(await o.pendingCount()).toBe(2);
  const seen: Command[] = [];
  await o.flush(async (c) => {
    seen.push(c);
    return { ok: true };
  });
  expect(seen[0].requestId).toBe(id);
  expect(seen[0].attempts).toBe(1);
});

test('a thrown network error counts as offline, not as a refusal', async () => {
  const o = make();
  await o.enqueue(chore);
  const r = await o.flush(async () => {
    throw new TypeError('network');
  });
  expect(r.stoppedOffline).toBe(true);
  expect(await o.pendingCount()).toBe(1);
});

test('a refused change is kept with the reason for review, and others still go', async () => {
  const o = make();
  await o.enqueue(chore);
  await o.enqueue({ ...chore, recordId: 'r2' });
  const r = await o.flush(async (c) => (c.recordId === 'r1' ? { ok: false, retry: false, reason: 'Your access to this was removed.' } : { ok: true }));
  expect(r).toEqual({ sent: 1, rejected: 1, stoppedOffline: false });
  const left = await o.list();
  expect(left).toHaveLength(1);
  expect(left[0]).toMatchObject({ state: 'rejected', reason: 'Your access to this was removed.' });
  expect(await o.pendingCount()).toBe(0);
  await o.dismiss(left[0].key);
  expect(await o.list()).toHaveLength(0);
});

test('stored commands are encrypted, and unreadable ones are dropped', async () => {
  const raw = memoryStorage();
  const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
  const o = make(sealedStorage(raw, key));
  await o.enqueue({ ...chore, payload: { note: 'secret surprise' } });
  const rows = await raw.all();
  expect(rows).toHaveLength(1);
  expect(rows[0].value).not.toContain('secret');
  expect(atob(rows[0].value)).not.toContain('secret');
  expect(await o.pendingCount()).toBe(1);
  // A different key cannot read it, and the row is removed instead of trusted.
  const other = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
  expect(await make(sealedStorage(raw, other)).list()).toHaveLength(0);
  expect(await raw.all()).toHaveLength(0);
});
