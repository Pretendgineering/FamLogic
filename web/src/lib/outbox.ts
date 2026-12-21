// The offline outbox (spec 04D, 12.7): changes made without a connection wait
// here, each with a requestId the server uses to apply it once, and are sent
// when the connection returns. Only deferrable kinds may be queued.

export interface Command {
  requestId: string;
  kind: string;
  groupId: string;
  recordId?: string;
  /** The revision the change was made against, so the server can merge or flag a conflict. */
  expectedRevision?: number;
  payload: Record<string, unknown>;
  createdAt: string;
  attempts: number;
  state: 'pending' | 'rejected';
  /** Why the server refused it, shown to the person; only set when rejected. */
  reason?: string;
}

/** Things that need a connection and so cannot wait here (04D, 12.7). */
const NEEDS_CONNECTION = new Set([
  'elevation.start',
  'grant.change',
  'preset.change',
  'sharing.change',
  'record.delete-others',
  'record.purge',
  'bulk.action',
  'money.transfer',
  'reward.spend',
  'account.change',
]);

export class NeedsConnection extends Error {
  constructor(readonly kind: string) {
    super('This needs a connection. Try again when you are online.');
  }
}

export function deferrable(kind: string): boolean {
  return !NEEDS_CONNECTION.has(kind);
}

/** A key-value store the outbox keeps its commands in. */
export interface Storage {
  all(): Promise<{ key: string; value: string }[]>;
  put(key: string, value: string): Promise<void>;
  remove(key: string): Promise<void>;
}

export function memoryStorage(): Storage {
  const m = new Map<string, string>();
  return {
    all: async () => [...m].map(([key, value]) => ({ key, value })),
    put: async (k, v) => void m.set(k, v),
    remove: async (k) => void m.delete(k),
  };
}

/** Encrypts every stored command with AES-GCM, so pending changes are unreadable at rest. */
export function sealedStorage(inner: Storage, key: CryptoKey): Storage {
  const enc = new TextEncoder();
  const b64 = (b: Uint8Array) => btoa(String.fromCharCode(...b));
  const unb64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
  return {
    all: async () => {
      const out: { key: string; value: string }[] = [];
      for (const row of await inner.all()) {
        const raw = unb64(row.value);
        try {
          const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: raw.slice(0, 12) }, key, raw.slice(12));
          out.push({ key: row.key, value: new TextDecoder().decode(plain) });
        } catch {
          await inner.remove(row.key); // unreadable (wrong key or damaged): drop it rather than trust it
        }
      }
      return out;
    },
    put: async (k, v) => {
      const iv = crypto.getRandomValues(new Uint8Array(12));
      const ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, enc.encode(v)));
      const joined = new Uint8Array(iv.length + ct.length);
      joined.set(iv);
      joined.set(ct, iv.length);
      await inner.put(k, b64(joined));
    },
    remove: (k) => inner.remove(k),
  };
}

/** What the server said about one command. */
export type SendResult = { ok: true } | { ok: false; retry: true } | { ok: false; retry: false; reason: string };

export class Outbox {
  constructor(
    private readonly store: Storage,
    private readonly newId: () => string = () => crypto.randomUUID(),
    private readonly now: () => Date = () => new Date(),
  ) {}

  /** Queue a change. Returns its requestId. Throws NeedsConnection for kinds that cannot wait. */
  async enqueue(c: { kind: string; groupId: string; recordId?: string; expectedRevision?: number; payload: Record<string, unknown> }): Promise<string> {
    if (!deferrable(c.kind)) throw new NeedsConnection(c.kind);
    const cmd: Command = { ...c, requestId: this.newId(), createdAt: this.now().toISOString(), attempts: 0, state: 'pending' };
    await this.store.put(`${cmd.createdAt}|${cmd.requestId}`, JSON.stringify(cmd));
    return cmd.requestId;
  }

  async list(): Promise<(Command & { key: string })[]> {
    const rows = await this.store.all();
    const out: (Command & { key: string })[] = [];
    for (const r of rows) {
      try {
        out.push({ ...(JSON.parse(r.value) as Command), key: r.key });
      } catch {
        await this.store.remove(r.key);
      }
    }
    return out.sort((a, b) => (a.key < b.key ? -1 : 1));
  }

  async pendingCount(): Promise<number> {
    return (await this.list()).filter((c) => c.state === 'pending').length;
  }

  /**
   * Send waiting changes oldest first, each with the same requestId it was
   * queued with, so a retry never applies twice. A connection failure stops
   * the run and keeps everything; a refusal keeps the change marked rejected,
   * with the reason, for the person to review.
   */
  async flush(send: (c: Command) => Promise<SendResult>): Promise<{ sent: number; rejected: number; stoppedOffline: boolean }> {
    let sent = 0;
    let rejected = 0;
    for (const c of await this.list()) {
      if (c.state !== 'pending') continue;
      let r: SendResult;
      try {
        r = await send(c);
      } catch {
        r = { ok: false, retry: true };
      }
      if (r.ok) {
        await this.store.remove(c.key);
        sent++;
      } else if (r.retry) {
        await this.store.put(c.key, JSON.stringify({ ...c, key: undefined, attempts: c.attempts + 1 }));
        return { sent, rejected, stoppedOffline: true };
      } else {
        await this.store.put(c.key, JSON.stringify({ ...c, key: undefined, state: 'rejected', reason: r.reason, attempts: c.attempts + 1 }));
        rejected++;
      }
    }
    return { sent, rejected, stoppedOffline: false };
  }

  /** Remove a rejected change once the person has seen it. */
  async dismiss(key: string): Promise<void> {
    await this.store.remove(key);
  }
}

/** The browser's IndexedDB as a Storage, plus a non-extractable key kept beside it. */
export async function browserStorage(name: string): Promise<{ storage: Storage; key: CryptoKey }> {
  const db = await new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(name, 1);
    req.onupgradeneeded = () => {
      req.result.createObjectStore('commands');
      req.result.createObjectStore('keys');
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
  const tx = <T>(store: string, mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest<T>) =>
    new Promise<T>((resolve, reject) => {
      const r = f(db.transaction(store, mode).objectStore(store));
      r.onsuccess = () => resolve(r.result);
      r.onerror = () => reject(r.error);
    });
  let key = await tx<CryptoKey | undefined>('keys', 'readonly', (s) => s.get('outbox'));
  if (!key) {
    key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
    await tx('keys', 'readwrite', (s) => s.put(key!, 'outbox'));
  }
  const storage: Storage = {
    all: async () => {
      const keys = await tx<IDBValidKey[]>('commands', 'readonly', (s) => s.getAllKeys());
      const vals = await tx<string[]>('commands', 'readonly', (s) => s.getAll());
      return keys.map((k, i) => ({ key: String(k), value: vals[i] }));
    },
    put: async (k, v) => void (await tx('commands', 'readwrite', (s) => s.put(v, k))),
    remove: async (k) => void (await tx('commands', 'readwrite', (s) => s.delete(k))),
  };
  return { storage, key };
}
