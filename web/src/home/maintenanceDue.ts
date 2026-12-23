// How a due maintenance job reads on a tile, and which come first across groups.
import type { MaintenanceDueItem } from '../api/client';

export type DueRow = MaintenanceDueItem & { group: string; groupId: string };

const rank = (d: DueRow) => (d.overdue ? 0 : d.soon ? 1 : 2);

// Overdue first, then soon, then the rest; within a kind by date, jobs by use last.
export function sortDue(rows: DueRow[]): DueRow[] {
  return [...rows].sort((a, b) => rank(a) - rank(b) || (a.dueOn ?? '9999').localeCompare(b.dueOn ?? '9999'));
}

export function dueText(d: MaintenanceDueItem): string {
  if (d.dueOn) return `${d.overdue ? 'overdue, was due' : 'due'} ${d.dueOn}`;
  if (d.remaining !== undefined) {
    const left = Math.round(d.remaining);
    return d.overdue ? `overdue by ${Math.abs(left)} ${d.unit}`.trim() : `${left} ${d.unit} left`.trim();
  }
  return d.overdue ? 'overdue' : 'due';
}
