// The day bar on a shared screen: a Timeline's blocks laid along a day, with a marker for now.
import type { TimelineBlock } from '../api/client';

export interface Segment {
  /** Percent of the bar from its start, and its width in percent. */
  left: number;
  width: number;
  label: string;
  emoji: string;
  color: string;
  /** Black or white, whichever reads on the colour. The label and emoji carry the meaning, never the colour alone. */
  ink: string;
  /** The block this piece belongs to; an overnight block is two pieces. */
  block: number;
}

const pct = (m: number) => (m / 1440) * 100;

/** Black or white text for a #rrggbb colour. */
export function inkFor(color: string): string {
  const m = /^#([0-9a-f]{6})$/i.exec(color);
  if (!m) return '#000000';
  const n = parseInt(m[1], 16);
  const r = (n >> 16) & 255;
  const g = (n >> 8) & 255;
  const b = n & 255;
  return 0.299 * r + 0.587 * g + 0.114 * b > 150 ? '#000000' : '#ffffff';
}

/** Blocks as bar pieces. A block that runs past midnight is drawn at the end of the day and again at the start. */
export function segments(blocks: TimelineBlock[]): Segment[] {
  const out: Segment[] = [];
  blocks.forEach((b, block) => {
    const color = b.color && /^#[0-9a-f]{6}$/i.test(b.color) ? b.color : '#888888';
    const piece = (from: number, to: number) => out.push({ left: pct(from), width: pct(to - from), label: b.label, emoji: b.emoji ?? '', color, ink: inkFor(color), block });
    if (b.end > b.start) piece(b.start, b.end);
    else {
      piece(b.start, 1440);
      if (b.end > 0) piece(0, b.end);
    }
  });
  return out;
}

/** The block that holds this minute of the day, or null in a gap. */
export function activeBlock(blocks: TimelineBlock[], minute: number): TimelineBlock | null {
  for (const b of blocks) {
    if (b.end > b.start ? minute >= b.start && minute < b.end : minute >= b.start || minute < b.end) return b;
  }
  return null;
}

/** Minutes after midnight in a time zone; falls back to the device's own time if the zone is unknown. */
export function minuteIn(zone: string, at: Date): number {
  try {
    const parts = new Intl.DateTimeFormat('en-GB', { timeZone: zone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(at);
    const h = Number(parts.find((p) => p.type === 'hour')?.value ?? NaN);
    const m = Number(parts.find((p) => p.type === 'minute')?.value ?? NaN);
    if (Number.isFinite(h) && Number.isFinite(m)) return h * 60 + m;
  } catch {
    // fall through to the device's time
  }
  return at.getHours() * 60 + at.getMinutes();
}
