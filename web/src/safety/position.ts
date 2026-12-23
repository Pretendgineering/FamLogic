// Where this device is, for an SOS or a Safe Journey that shares it. The browser or phone only reports readings;
// the server decides which ones may be shared, so nothing here knows about private zones. Two readings are sent:
// the current one and the one before it, so a person who walks into a hidden place still has a reading from
// outside it on record.
import type { SafetyFix } from '../api/client';

let previous: SafetyFix | undefined;

/** One reading, or nothing when the device cannot give one soon (no permission, no signal, no support). */
export function readFix(timeoutMs = 8000): Promise<SafetyFix | undefined> {
  return new Promise((resolve) => {
    if (typeof navigator === 'undefined' || !navigator.geolocation) return resolve(undefined);
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ lat: p.coords.latitude, lng: p.coords.longitude, accuracyM: Math.round(p.coords.accuracy), at: new Date(p.timestamp).toISOString() }),
      () => resolve(undefined),
      { enableHighAccuracy: true, timeout: timeoutMs, maximumAge: 30000 },
    );
  });
}

/** The body for a position update: the reading now and the one before it, then this one becomes "before". */
export async function positionBody(): Promise<{ position?: SafetyFix; lastKnown?: SafetyFix } | undefined> {
  const now = await readFix();
  if (!now) return undefined;
  const body = { position: now, lastKnown: previous };
  previous = now;
  return body;
}
