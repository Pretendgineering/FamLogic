// A fresh id for a change, so a repeated send is applied once. crypto.randomUUID
// only exists on secure pages, and a family server is often opened over plain
// http on the home network, so fall back to random bytes.
export function newChangeId(): string {
  const c = globalThis.crypto;
  if (c?.randomUUID) return c.randomUUID();
  const b = c.getRandomValues(new Uint8Array(16));
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
}
