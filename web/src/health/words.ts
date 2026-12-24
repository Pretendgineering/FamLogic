// What the Health screen says. Values and units are shown exactly as the person typed them,
// so a number never changes through rounding or conversion.
import type { HealthEntry } from '../api/client';

export const metrics: { id: string; label: string; units: string[] }[] = [
  { id: 'weight', label: 'Weight', units: ['kg', 'lb', 'st'] },
  { id: 'height', label: 'Height', units: ['cm', 'in', 'ft'] },
  { id: 'blood_pressure', label: 'Blood pressure', units: ['mmHg'] },
  { id: 'heart_rate', label: 'Heart rate', units: ['bpm'] },
  { id: 'temperature', label: 'Temperature', units: ['C', 'F'] },
  { id: 'oxygen', label: 'Oxygen', units: ['%'] },
];
export const waterUnits = ['ml', 'oz', 'cups', 'L'];

export const metricLabel = (id: string | undefined): string => metrics.find((m) => m.id === id)?.label ?? id ?? '';

/** The figure and unit as typed, for example "72.5 kg" or "120/80 mmHg". */
export function figure(e: HealthEntry): string {
  return [e.value, e.unit].filter((x) => x).join(' ');
}

export function minutesWords(mins: number): string {
  const h = Math.floor(mins / 60);
  const m = Math.round(mins % 60);
  if (h === 0) return `${m} minutes`;
  return m === 0 ? `${h} ${h === 1 ? 'hour' : 'hours'}` : `${h} h ${m} min`;
}

export function sleepWords(e: HealthEntry): string {
  if (!e.startedAt) return 'Sleep';
  const mins = (Date.parse(e.at) - Date.parse(e.startedAt)) / 60000;
  return `${e.nap ? 'Nap' : 'Sleep'}, ${minutesWords(mins)}${e.quality ? `, quality ${e.quality} of 5` : ''}`;
}

export function headline(e: HealthEntry): string {
  if (e.kind === 'measure') return `${metricLabel(e.metric)}: ${figure(e)}`;
  if (e.kind === 'water') return `Water: ${figure(e)}`;
  return sleepWords(e);
}

/** A local date and time for display. */
export function when(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, { weekday: 'short', day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
}

/** A datetime-local value for an RFC 3339 time, in the person's own zone. */
export function localInput(iso: string): string {
  const d = new Date(iso);
  const z = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${z(d.getMonth() + 1)}-${z(d.getDate())}T${z(d.getHours())}:${z(d.getMinutes())}`;
}

/** The time a datetime-local value means, as RFC 3339 UTC. Empty when it is not a time. */
export function fromLocalInput(v: string): string {
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? '' : d.toISOString();
}

/** The time between doses as the person set it, never as a suggestion. */
export function gapWords(mins: number): string {
  if (mins <= 0) return 'No time between doses set';
  if (mins % 60 === 0) {
    const h = mins / 60;
    return `At least ${h} ${h === 1 ? 'hour' : 'hours'} between doses`;
  }
  return mins < 60 ? `At least ${mins} minutes between doses` : `At least ${Math.floor(mins / 60)} h ${mins % 60} min between doses`;
}

/** Hours or minutes typed with a unit, as minutes. -1 when it is not a whole, non-negative number; 0 when empty. */
export function gapMinutes(amount: string, unit: 'minutes' | 'hours'): number {
  const t = amount.trim().replace(',', '.');
  if (t === '') return 0;
  const n = Number(t);
  if (!Number.isFinite(n) || n < 0) return -1;
  const mins = unit === 'hours' ? Math.round(n * 60) : n;
  return Number.isInteger(mins) && mins <= 7 * 24 * 60 ? mins : -1;
}

/** The amount and unit to show again for stored minutes, in hours when it comes out even. */
export function gapFields(mins: number): { amount: string; unit: 'minutes' | 'hours' } {
  if (mins <= 0) return { amount: '', unit: 'hours' };
  return mins % 60 === 0 ? { amount: String(mins / 60), unit: 'hours' } : { amount: String(mins), unit: 'minutes' };
}

/** How long before now an RFC 3339 time was, in words, or '' when it is in the future. */
export function agoWords(iso: string, now: number): string {
  const mins = Math.round((now - Date.parse(iso)) / 60000);
  return mins < 0 ? '' : minutesWords(mins);
}

/** The nearest dose taken to a time, within the gap, or null. */
export function nearDose(doses: { at: string; outcome: string }[], at: string, gapMins: number): { at: string; mins: number } | null {
  if (gapMins <= 0) return null;
  let best: { at: string; mins: number } | null = null;
  for (const d of doses) {
    if (d.outcome !== 'taken') continue;
    const mins = Math.abs(Date.parse(at) - Date.parse(d.at)) / 60000;
    if (mins < gapMins && (best === null || mins < best.mins)) best = { at: d.at, mins: Math.round(mins) };
  }
  return best;
}

export const sectionLabels: Record<string, string> = {
  measure: 'measurements',
  water: 'water',
  sleep: 'sleep',
  medicines: 'medicines',
  conditions: 'allergies and conditions',
};
export const allSections = ['measure', 'water', 'sleep', 'medicines', 'conditions'];

/** "medicines", "water and sleep", "measurements, water and sleep", or "everything". */
export function sectionWords(sections: string[]): string {
  if (allSections.every((x) => sections.includes(x))) return 'everything';
  const names = allSections.filter((x) => sections.includes(x)).map((x) => sectionLabels[x]);
  if (names.length <= 1) return names.join('');
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
}

/** The line that says who can read a person's records, shown before they add anything. */
export function whoReads(grants: { mine: boolean; carer: string; sections: string[]; endsOn?: string }[], nameOf: (id: string) => string): string[] {
  const mine = grants.filter((g) => g.mine);
  if (mine.length === 0) return ['Only you can read your health records. No one else, a Group Admin included.'];
  return mine.map((g) => `${nameOf(g.carer)} can read your ${sectionWords(g.sections)}${g.endsOn ? ` until ${g.endsOn}` : ''}.`);
}
