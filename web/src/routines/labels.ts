// Plain words for routines: what a run says about itself, a step's time, and
// how a routine repeats. Nothing here scores or blames anyone.
import type { Routine, RoutineHelp, RoutineRun, RoutineRunStep } from '../api/client';

export const closeWords: Record<string, string> = {
  scheduled_end: 'Time was up',
  all_done: 'All done',
  next_start: 'A new one began',
  manual: 'Ended',
  left_place: 'Ended on leaving',
};

export function progress(run: RoutineRun): { done: number; total: number } {
  return { done: run.steps.filter((s) => s.doneAt).length, total: run.steps.length };
}

/** The first step still to do, which a guided view shows on its own. */
export function currentStep(run: RoutineRun): RoutineRunStep | undefined {
  return run.steps.find((s) => !s.doneAt);
}

export function duration(secs: number): string {
  if (secs <= 0) return '';
  const m = Math.floor(secs / 60);
  const s = secs % 60;
  if (m >= 60) return `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ''}`;
  if (m === 0) return `${s} sec`;
  return s ? `${m} min ${s} sec` : `${m} min`;
}

export function stepTime(s: Pick<RoutineRunStep, 'durationKind' | 'durationSecs' | 'extraSecs'>): string {
  if (s.durationKind === 'none' || s.durationSecs <= 0) return '';
  const total = duration(s.durationSecs + s.extraSecs);
  return s.durationKind === 'minimum' ? `At least ${total}` : `About ${total}`;
}

export function runNote(run: RoutineRun): string {
  if (!run.closedAt) return run.endsAt ? `Until ${new Date(run.endsAt).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}` : '';
  const left = run.steps.filter((s) => !s.doneAt).length;
  const why = closeWords[run.closeReason ?? 'manual'] ?? 'Ended';
  return left && !run.complete ? `${why}, ${left} ${left === 1 ? 'step' : 'steps'} left` : why;
}

export function helpLine(h: RoutineHelp, who: string, step: string): string {
  return h.kind === 'more_time' ? `${who} would like more time for ${step}` : `${who} would like help with ${step}`;
}

export const routineRepeats: { id: string; label: string; rule: string }[] = [
  { id: 'daily', label: 'Every day', rule: 'FREQ=DAILY' },
  { id: 'weekdays', label: 'Every weekday', rule: 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR' },
  { id: 'weekends', label: 'Every weekend', rule: 'FREQ=WEEKLY;BYDAY=SA,SU' },
  { id: 'weekly', label: 'Every week', rule: 'FREQ=WEEKLY' },
];

/** How a routine is started, in words. */
export function whenLine(r: Routine, names: Map<string, string>): string {
  const who = r.members.map((m) => names.get(m) ?? 'Someone').join(', ');
  if (r.kind === 'reference') return 'To read';
  if (!r.start) return who ? `Started by hand for ${who}` : 'Started by hand';
  const t = new Date(r.start).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  const how = routineRepeats.find((x) => x.rule === r.rule)?.label ?? (r.rule ? 'On a repeat' : 'Once');
  return `${how} at ${t}${who ? ` for ${who}` : ''}`;
}

/** Seconds the person is given for a step, or 0 when it is untimed. Extra time they were given adds on. */
export function allowedSecs(s: Pick<RoutineRunStep, 'durationKind' | 'durationSecs' | 'extraSecs'>): number {
  return s.durationKind === 'none' || s.durationSecs <= 0 ? 0 : s.durationSecs + s.extraSecs;
}

/** How a step's clock reads: time left, or that the time is up. Time up never finishes or skips the step. */
export function clockWords(allowed: number, elapsed: number): string {
  if (allowed <= 0) return '';
  const left = allowed - elapsed;
  if (left <= 0) return 'The time is up. Finish when you are ready, or ask for more time.';
  return `${duration(Math.ceil(left))} left`;
}

/** About how long the steps still to do are meant to take together, or an empty string when none are timed. */
export function estimateLeft(run: RoutineRun): string {
  const secs = run.steps.filter((s) => !s.doneAt).reduce((n, s) => n + allowedSecs(s), 0);
  return secs > 0 ? `About ${duration(Math.ceil(secs / 60) * 60)} to go` : '';
}

/** The fraction of a step's time used, from 0 to 1. A step with no time stays at 0. */
export function usedFraction(allowed: number, elapsed: number): number {
  return allowed > 0 ? Math.min(1, Math.max(0, elapsed / allowed)) : 0;
}
