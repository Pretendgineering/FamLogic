// The live stream: one server-sent-events connection that says "group X is now
// at sequence N". It carries no record contents. EventSource cannot send the
// sign-in header, so this reads the stream with fetch.
export interface Hint {
  group: string;
  seq: number;
}

export type LiveState = 'connecting' | 'live' | 'offline';

/** Splits a text stream into events. Comment lines (keep-alives) are ignored. */
export class SseParser {
  private buf = '';

  push(text: string): { event: string; data: string }[] {
    this.buf += text.replace(/\r\n/g, '\n');
    const out: { event: string; data: string }[] = [];
    let i: number;
    while ((i = this.buf.indexOf('\n\n')) >= 0) {
      const block = this.buf.slice(0, i);
      this.buf = this.buf.slice(i + 2);
      let event = 'message';
      const data: string[] = [];
      for (const line of block.split('\n')) {
        if (line.startsWith(':') || line === '') continue;
        const c = line.indexOf(':');
        const field = c < 0 ? line : line.slice(0, c);
        const value = c < 0 ? '' : line.slice(c + 1).replace(/^ /, '');
        if (field === 'event') event = value;
        else if (field === 'data') data.push(value);
      }
      if (data.length) out.push({ event, data: data.join('\n') });
    }
    return out;
  }
}

export function parseHint(data: string): Hint | null {
  try {
    const v = JSON.parse(data) as Partial<Hint>;
    if (typeof v.group === 'string' && typeof v.seq === 'number') return { group: v.group, seq: v.seq };
  } catch {
    /* ignore */
  }
  return null;
}

export class Live {
  private abort: AbortController | null = null;
  private stopped = false;

  constructor(
    private readonly token: () => string | null,
    private readonly onHint: (h: Hint) => void,
    private readonly onState: (s: LiveState) => void,
    private readonly fetcher: typeof fetch = (...a) => fetch(...a),
    private readonly wait: (ms: number) => Promise<void> = (ms) => new Promise((r) => setTimeout(r, ms)),
  ) {}

  start(): void {
    this.stopped = false;
    void this.loop();
  }

  stop(): void {
    this.stopped = true;
    this.abort?.abort();
  }

  private async loop(): Promise<void> {
    let delay = 1000;
    while (!this.stopped) {
      this.onState('connecting');
      try {
        const t = this.token();
        if (!t) return;
        this.abort = new AbortController();
        const res = await this.fetcher('/v1/events', { headers: { Authorization: `Bearer ${t}`, Accept: 'text/event-stream' }, signal: this.abort.signal });
        if (res.status === 401) {
          this.onState('offline');
          return; // signed out or revoked: do not keep asking
        }
        if (!res.ok || !res.body) throw new Error('stream refused');
        this.onState('live');
        delay = 1000;
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        const parser = new SseParser();
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          for (const ev of parser.push(dec.decode(value, { stream: true }))) {
            if (ev.event === 'hint') {
              const h = parseHint(ev.data);
              if (h) this.onHint(h);
            }
          }
        }
      } catch {
        /* fall through to reconnect */
      }
      if (this.stopped) return;
      this.onState('offline');
      await this.wait(delay);
      delay = Math.min(delay * 2, 30000);
    }
  }
}
