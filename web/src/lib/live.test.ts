import { expect, test } from 'vitest';
import { Live, parseHint, SseParser, type Hint, type LiveState } from './live';
import { Feed } from './feed';

test('events are split on blank lines and keep-alives are ignored', () => {
  const p = new SseParser();
  expect(p.push(': connected\n\nevent: hint\ndata: {"group":"g1","se')).toEqual([]);
  expect(p.push('q":4}\n\n: keep-alive\n\nevent: hint\ndata: {"group":"g2","seq":1}\n\n')).toEqual([
    { event: 'hint', data: '{"group":"g1","seq":4}' },
    { event: 'hint', data: '{"group":"g2","seq":1}' },
  ]);
});

test('a hint needs a group and a sequence', () => {
  expect(parseHint('{"group":"g","seq":3}')).toEqual({ group: 'g', seq: 3 });
  expect(parseHint('{"group":"g"}')).toBeNull();
  expect(parseHint('nope')).toBeNull();
});

function streamOf(...chunks: string[]): Response {
  const enc = new TextEncoder();
  return new Response(
    new ReadableStream({
      start(c) {
        for (const x of chunks) c.enqueue(enc.encode(x));
        c.close();
      },
    }),
    { status: 200 },
  );
}

test('the stream delivers hints, reports its state, and reconnects after it ends', async () => {
  const hints: Hint[] = [];
  const states: LiveState[] = [];
  let calls = 0;
  let live!: Live;
  const fetcher = (async () => {
    calls++;
    if (calls === 1) return streamOf(': hi\n\n', 'event: hint\ndata: {"group":"g","seq":2}\n\n');
    live.stop();
    return streamOf('event: hint\ndata: {"group":"g","seq":3}\n\n');
  }) as unknown as typeof fetch;
  live = new Live(() => 'tok', (h) => hints.push(h), (s) => states.push(s), fetcher, async () => {});
  live.start();
  await new Promise((r) => setTimeout(r, 50));
  expect(hints.map((h) => h.seq)).toEqual([2, 3]);
  expect(states).toContain('live');
  expect(states).toContain('offline');
  expect(calls).toBe(2);
});

test('a refused sign-in stops the stream instead of retrying', async () => {
  let calls = 0;
  const live = new Live(() => 'tok', () => {}, () => {}, (async () => {
    calls++;
    return new Response('{}', { status: 401 });
  }) as unknown as typeof fetch, async () => {});
  live.start();
  await new Promise((r) => setTimeout(r, 30));
  expect(calls).toBe(1);
});

test('the feed asks from its remembered cursor until nothing new arrives', async () => {
  const mem = new Map<string, string>();
  const store = { getItem: (k: string) => mem.get(k) ?? null, setItem: (k: string, v: string) => void mem.set(k, v) };
  const pages = [
    { next: 3, changes: [{ seq: 2, kind: 'chores.created', recordId: 'r1', at: 'x' }, { seq: 3, kind: 'chores.updated', recordId: 'r1', at: 'x' }] },
    { next: 5, changes: [] },
  ];
  const asked: number[] = [];
  const seen: number[] = [];
  const feed = new Feed({ groupChanges: async (_g: string, after: number) => { asked.push(after); return pages.shift() ?? { next: after, changes: [] }; } }, store, (_g, c) => seen.push(...c.map((x) => x.seq)));
  expect(await feed.catchUp('g')).toBe(2);
  expect(asked).toEqual([0, 3]);
  expect(seen).toEqual([2, 3]);
  expect(feed.cursor('g')).toBe(5);
  // A later call starts from where it got to.
  asked.length = 0;
  await feed.catchUp('g');
  expect(asked[0]).toBe(5);
});
