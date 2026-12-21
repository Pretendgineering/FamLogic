// The four tabs, in the order the spec fixes (06T), with a plain icon each.
import type { TaskTab } from '../api/client';

export const tabs: { id: TaskTab; label: string; icon: string }[] = [
  { id: 'tasks', label: 'Tasks', icon: 'M5 13l4 4L19 7' },
  { id: 'checklists', label: 'Checklists', icon: 'M4 6l2 2 3-3M12 7h8M4 14l2 2 3-3M12 15h8' },
  { id: 'chores', label: 'Chores', icon: 'M20 12a8 8 0 1 1-2.5-5.8M20 4v4h-4' },
  { id: 'routines', label: 'Routines', icon: 'M4 9h12l-3-3M20 15H8l3 3' },
];

export const kindTab: Record<string, TaskTab> = { single: 'tasks', checklist: 'checklists', chore: 'chores', routine: 'routines' };

/** A datetime-local value to the RFC 3339 the server stores, and back. */
export function toServerTime(local: string): string {
  if (!local) return '';
  const d = new Date(local);
  return Number.isNaN(d.getTime()) ? '' : d.toISOString().replace('.000Z', 'Z');
}
export function toLocalInput(iso: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}
export function showTime(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
}
