// Small helpers for the Cameras screen.

/** The clock time a picture was taken, in the person's own locale and zone. */
export function takenAt(at: Date): string {
  return at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}

/** The kinds of object people most often want alerts for, in the order shown. Frigate may report others. */
export const alertKinds = ['person', 'car', 'dog', 'cat', 'package', 'bicycle'];

/** A kind of object as a person reads it. */
export function kindLabel(kind: string): string {
  const t = kind.replace(/_/g, ' ');
  return t.charAt(0).toUpperCase() + t.slice(1);
}

/** Every kind to show as a tick: the usual ones, then any other the person already picked. */
export function kindsToShow(picked: string[]): string[] {
  return [...alertKinds, ...picked.filter((k) => !alertKinds.includes(k))];
}

/** The picked kinds after one is ticked or cleared, with no repeats. */
export function toggleKind(picked: string[], kind: string, on: boolean): string[] {
  const rest = picked.filter((k) => k !== kind);
  return on ? [...rest, kind] : rest;
}

/** What the admin is told about Frigate: nothing when it is fine. */
export function frigateNote(status: string | undefined): string {
  return status === 'offline' ? 'Frigate could not be reached. The server will keep trying.' : '';
}
