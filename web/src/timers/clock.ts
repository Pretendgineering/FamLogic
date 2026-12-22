// Time words for timers. The server holds instants; the screen only counts down
// to an end instant it was given, so a restart or a second device always agrees.
import type { Timer } from '../api/client';

export function clock(totalSecs: number): string {
  const s = Math.max(0, Math.round(totalSecs));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const p = (n: number) => String(n).padStart(2, '0');
  return h > 0 ? `${h}:${p(m)}:${p(sec)}` : `${m}:${p(sec)}`;
}

export function stopwatchClock(ms: number): string {
  const cs = Math.floor(Math.max(0, ms) / 10) % 100;
  return `${clock(Math.floor(Math.max(0, ms) / 1000))}.${String(cs).padStart(2, '0')}`;
}

/** Seconds left on a timer at this instant. */
export function secsLeft(t: Pick<Timer, 'state' | 'endsAt' | 'remainingSecs'>, now: number): number {
  if (t.state === 'running' && t.endsAt) return Math.max(0, (Date.parse(t.endsAt) - now) / 1000);
  if (t.state === 'done') return 0;
  return t.remainingSecs;
}

/** Milliseconds on a stopwatch at this instant. */
export function elapsed(t: Pick<Timer, 'state' | 'startedAt' | 'elapsedMs'>, now: number): number {
  if (t.state === 'running' && t.startedAt) return t.elapsedMs + Math.max(0, now - Date.parse(t.startedAt));
  return t.elapsedMs;
}

/** Fraction of a timer used, 0 to 1, for a bar or ring. */
export function used(t: Pick<Timer, 'durationSecs' | 'state' | 'endsAt' | 'remainingSecs'>, now: number): number {
  if (t.durationSecs <= 0) return 0;
  return Math.min(1, Math.max(0, 1 - secsLeft(t, now) / t.durationSecs));
}

export const stateWords: Record<string, string> = {
  idle: 'Ready',
  running: 'Running',
  paused: 'Paused',
  done: 'Time is up',
  cancelled: 'Cancelled',
};

/** Which buttons fit a state. */
export function actionsFor(t: Pick<Timer, 'state' | 'kind'>): ('start' | 'pause' | 'resume' | 'reset' | 'cancel')[] {
  switch (t.state) {
    case 'idle':
      return ['start', 'cancel'];
    case 'running':
      return ['pause', 'reset', 'cancel'];
    case 'paused':
      return ['resume', 'reset', 'cancel'];
    case 'done':
      return ['start', 'reset', 'cancel'];
    default:
      return [];
  }
}
