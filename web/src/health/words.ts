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
