// What a journey says in plain words. No position ever appears here: only a destination and an estimate.

export type RecipientChoice = 'none' | 'both' | 'departure' | 'eta';

export const recipientChoices: { value: RecipientChoice; label: string }[] = [
  { value: 'none', label: 'Not told' },
  { value: 'both', label: 'Told I left, and my ETA' },
  { value: 'departure', label: 'Told I left only' },
  { value: 'eta', label: 'My ETA only' },
];

export function choiceGrants(c: RecipientChoice): { departure: boolean; eta: boolean } {
  return { departure: c === 'both' || c === 'departure', eta: c === 'both' || c === 'eta' };
}

export function choiceOf(departure: boolean, eta: boolean): RecipientChoice {
  return departure && eta ? 'both' : departure ? 'departure' : eta ? 'eta' : 'none';
}

/** The estimate as a sentence: about N minutes, or why there is none. */
export function etaWords(etaAt: string, state: string, now: Date): string {
  if (state === '' ) return 'ETA not shared with you';
  if (state === 'unavailable' || etaAt === '') return 'No estimate yet';
  const mins = Math.round((new Date(etaAt).getTime() - now.getTime()) / 60000);
  const base = mins <= 0 ? 'Due now' : mins === 1 ? 'About 1 minute' : `About ${mins} minutes`;
  return state === 'stale' ? `${base}, not updated for a while` : base;
}
