import type { SafetyAlert, SafetyNudge, SafetyRideAnswer, SafetySosRecipient } from '../api/client';

export const dayNames = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

/** Minutes after midnight as a 24-hour time. */
export function minutesToTime(m: number): string {
  const h = Math.floor(m / 60) % 24;
  return `${String(h).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
}

/** A typed "HH:MM" as minutes after midnight, or undefined when it is not a time. */
export function timeToMinutes(v: string): number | undefined {
  const m = /^(\d{1,2}):(\d{2})$/.exec(v.trim());
  if (!m) return undefined;
  const h = Number(m[1]);
  const mi = Number(m[2]);
  return h < 24 && mi < 60 ? h * 60 + mi : undefined;
}

/** What an alert says in words. It never claims delivery, a response or that help is coming. */
export function alertLine(a: Pick<SafetyAlert, 'kind' | 'subject' | 'subjectId'>, me: string): string {
  const who = a.subject === me ? 'You' : a.subject;
  return a.kind === 'missed_arrival' ? `${who} did not check in by the end of the arrival window` : `${who} checked in`;
}

export const nudgeLabels: Record<SafetyNudge['kind'], string> = { heart: 'Heart', thumbs_up: 'Thumbs up', here_i_am: 'Here I am', call_me: 'Call me', where_are_you: 'Where are you?' };

/** What a nudge says to its reader. */
export function nudgeLine(n: Pick<SafetyNudge, 'kind' | 'from'>): string {
  switch (n.kind) {
    case 'heart': return `${n.from} sent a heart`;
    case 'thumbs_up': return `${n.from} sent a thumbs up`;
    case 'here_i_am': return `${n.from} says here I am`;
    case 'call_me': return `${n.from} asks you to call`;
    default: return `${n.from} asks where you are`;
  }
}

/** A ride answer in words, with the person's own estimate and whether it is old. */
export function rideAnswerLine(a: Pick<SafetyRideAnswer, 'name' | 'answer' | 'etaMin' | 'etaState'>): string {
  if (a.answer === 'cannot') return `${a.name} cannot`;
  if (a.answer !== 'on_my_way') return `${a.name} has not answered`;
  const base = `${a.name} is on the way, about ${a.etaMin} ${a.etaMin === 1 ? 'minute' : 'minutes'}`;
  return a.etaState === 'stale' ? `${base}, not updated for a while` : base;
}

/** What a contact's row says: how the notice went, and separately whether and how they answered. */
export function sosRecipientLine(r: Pick<SafetySosRecipient, 'name' | 'state' | 'response' | 'etaMin'> & { distanceM?: number; close?: boolean }, locale = defaultLocale()): string {
  const sent = r.state === 'simulated' ? 'Would have been sent' : r.state === 'failed' ? 'Could not be sent' : 'Sent';
  let answer = r.response === 'on_my_way' ? `on the way, about ${r.etaMin} ${r.etaMin === 1 ? 'minute' : 'minutes'}` : r.response === 'seen' ? 'has seen it' : 'no answer yet';
  if (r.response === 'on_my_way' && r.close) answer += ', close by now';
  else if (r.response === 'on_my_way' && (r.distanceM ?? 0) > 0) answer += `, about ${distanceWords(r.distanceM ?? 0, locale)} away`;
  return `${r.name}: ${sent}, ${answer}`;
}

/** The person's own language decides whether distances are in miles or kilometres. */
export function defaultLocale(): string {
  return typeof navigator === 'undefined' ? 'en' : navigator.language || 'en';
}

const milesRegions = new Set(['US', 'GB', 'LR', 'MM']);

/** Metres in words, in miles where the language's region uses them (the United States, the United Kingdom) and kilometres elsewhere. Always rounded, never exact. */
export function distanceWords(metres: number, locale = 'en'): string {
  const region = locale.split(/[-_]/)[1]?.toUpperCase() ?? '';
  if (milesRegions.has(region)) {
    const miles = metres / 1609.344;
    if (miles < 0.2) return `${Math.max(1, Math.round(metres * 3.28084 / 100)) * 100} feet`;
    const one = Math.round(miles * 10) / 10;
    return `${one} ${one === 1 ? 'mile' : 'miles'}`;
  }
  if (metres < 1000) return `${Math.round(metres / 100) * 100} metres`;
  const km = Math.round(metres / 100) / 10;
  return `${km} km`;
}

/**
 * Where someone is, in words. A reading older than three minutes is called the last known position, and the
 * line never says why: whether the person is somewhere hidden is nobody else's to know.
 */
export function positionLine(p: { lat: number; lng: number; accuracyM: number; at: string; live: boolean }, at: (iso: string) => string = (iso) => iso.slice(11, 16)): string {
  const spot = `${p.lat.toFixed(5)}, ${p.lng.toFixed(5)}`;
  const near = p.accuracyM > 0 ? `, within about ${p.accuracyM} metres` : '';
  return p.live ? `Where they are now: ${spot}${near}, as of ${at(p.at)}.` : `Last known position: ${spot}${near}, from ${at(p.at)}. They may be somewhere else now.`;
}

/** One item per line, as typed in the card's text boxes. */
export const linesToItems = (text: string): string[] => text.split('\n').map((l) => l.trim()).filter((l) => l !== '');
export const itemsToLines = (items: readonly string[]): string => items.join('\n');

/** Who read the card and when, for its owner. */
export const viewLine = (v: { viewer: string; at: string }): string => `${v.viewer} read it on ${v.at.slice(0, 10)}`;

/** What a Safe Journey says about who is watching. Nobody is shown as watching until they acknowledge. */
export function watchingLine(j: { watching: string; watchers: readonly { name: string; state: string }[] }): string {
  if (j.watching === 'nobody') return 'Nobody was asked to watch.';
  const names = j.watchers.filter((w) => w.state === 'acknowledged').map((w) => w.name);
  if (names.length === 0) return 'Waiting for someone to watch.';
  return `Watched by ${names.join(', ')}.`;
}

export const journeyStateLine: Record<string, string> = { active: 'On now', arrived: 'Arrived safely', ended: 'Ended', missed: 'Not arrived in time' };

/** A number safe to put in a tel: link: digits and a leading plus only. Empty when nothing usable is left. */
export function phoneHref(value: string): string {
  const cleaned = value.trim().replace(/(?!^\+)[^\d]/g, '');
  return /\d{3,}/.test(cleaned) ? `tel:${cleaned}` : '';
}

/** The first phone number on a contact card linked to this person, as a tel: link, or empty. */
export function callLinkFor(contacts: readonly { member: string; details: readonly { kind: string; value: string }[] }[], membershipId: string): string {
  for (const c of contacts) {
    if (c.member !== membershipId) continue;
    for (const d of c.details) {
      if (d.kind !== 'phone') continue;
      const href = phoneHref(d.value);
      if (href !== '') return href;
    }
  }
  return '';
}

/** Opens the device's own map app at a position; nothing is sent by FamLogic. */
export const directionsHref = (p: { lat: number; lng: number }): string => `geo:${p.lat.toFixed(5)},${p.lng.toFixed(5)}?q=${p.lat.toFixed(5)},${p.lng.toFixed(5)}`;
