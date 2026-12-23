export type Setting = { travelMinutes?: number; prepMinutes?: number; bufferMinutes?: number };

/** One plain line for a setting, or empty when none is set. */
export function leaveText(s: Setting): string {
  if (!s.travelMinutes) return '';
  const parts = [`${s.travelMinutes} min to get there`];
  if (s.prepMinutes) parts.push(`${s.prepMinutes} min to get ready`);
  if (s.bufferMinutes) parts.push(`${s.bufferMinutes} min to spare`);
  return parts.join(', ') + '.';
}

/** The numbers typed in the form, or what is wrong with them. Empty minutes mean the default. */
export function readForm(travel: string, prep: string, buffer: string, trip: string): { ok: true; body: { travelMinutes?: number; prepMinutes?: number; bufferMinutes?: number; savedTripId?: string } } | { ok: false; error: string } {
  const num = (v: string) => (v.trim() === '' ? undefined : Number(v));
  const t = num(travel), p = num(prep), b = num(buffer);
  if (!trip && (t === undefined || !Number.isInteger(t) || t < 1 || t > 720)) return { ok: false, error: 'Give the minutes it takes to get there, 1 to 720, or choose a saved trip.' };
  if (p !== undefined && (!Number.isInteger(p) || p < 0 || p > 240)) return { ok: false, error: 'Getting ready is 0 to 240 minutes.' };
  if (b !== undefined && (!Number.isInteger(b) || b < 0 || b > 120)) return { ok: false, error: 'Time to spare is 0 to 120 minutes.' };
  return { ok: true, body: { ...(trip ? { savedTripId: trip } : { travelMinutes: t }), prepMinutes: p, bufferMinutes: b } };
}
