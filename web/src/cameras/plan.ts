// Small helpers for the Cameras screen.

/** The clock time a picture was taken, in the person's own locale and zone. */
export function takenAt(at: Date): string {
  return at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}
