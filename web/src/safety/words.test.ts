import { describe, expect, it } from 'vitest';
import { alertLine, minutesToTime, nudgeLine, rideAnswerLine, sosRecipientLine, timeToMinutes, linesToItems, itemsToLines, viewLine, watchingLine, positionLine, distanceWords, callLinkFor, directionsHref, phoneHref } from './words';

describe('safety words', () => {
  it('reads and writes times', () => {
    expect(timeToMinutes('15:05')).toBe(905);
    expect(timeToMinutes('24:00')).toBeUndefined();
    expect(timeToMinutes('nine')).toBeUndefined();
    expect(minutesToTime(905)).toBe('15:05');
    expect(minutesToTime(0)).toBe('00:00');
  });
  it('words an alert without claiming anything about help', () => {
    expect(alertLine({ kind: 'missed_arrival', subject: 'Robin', subjectId: 'm2' }, 'Casey')).toBe('Robin did not check in by the end of the arrival window');
    expect(alertLine({ kind: 'checkin', subject: 'Casey', subjectId: 'm1' }, 'Casey')).toBe('You checked in');
  });
  it('words nudges and ride answers', () => {
    expect(nudgeLine({ kind: 'call_me', from: 'Sam' })).toBe('Sam asks you to call');
    expect(rideAnswerLine({ name: 'Pat', answer: '', etaMin: 0, etaState: 'unavailable' })).toBe('Pat has not answered');
    expect(rideAnswerLine({ name: 'Pat', answer: 'on_my_way', etaMin: 1, etaState: 'ok' })).toBe('Pat is on the way, about 1 minute');
    expect(rideAnswerLine({ name: 'Pat', answer: 'on_my_way', etaMin: 12, etaState: 'stale' })).toBe('Pat is on the way, about 12 minutes, not updated for a while');
    expect(rideAnswerLine({ name: 'Pat', answer: 'cannot', etaMin: 0, etaState: 'unavailable' })).toBe('Pat cannot');
  });
  it('words an SOS row with sent and answered apart and never claims help', () => {
    expect(sosRecipientLine({ name: 'Jules', state: 'sent', response: '', etaMin: 0 })).toBe('Jules: Sent, no answer yet');
    expect(sosRecipientLine({ name: 'Jules', state: 'sent', response: 'on_my_way', etaMin: 15 })).toBe('Jules: Sent, on the way, about 15 minutes');
    expect(sosRecipientLine({ name: 'Pat', state: 'failed', response: '', etaMin: 0 })).toBe('Pat: Could not be sent, no answer yet');
    expect(sosRecipientLine({ name: 'Pat', state: 'simulated', response: 'seen', etaMin: 0 })).toBe('Pat: Would have been sent, has seen it');
  });
  it('turns lines into card items and back, and words who read a card', () => {
    expect(linesToItems('Peanuts\n  \n Bee stings ')).toEqual(['Peanuts', 'Bee stings']);
    expect(itemsToLines(['Peanuts', 'Bee stings'])).toBe('Peanuts\nBee stings');
    expect(viewLine({ viewer: 'Jules', at: '2026-12-23T10:00:00Z' })).toBe('Jules read it on 2026-12-23');
  });
  it('shows nobody as watching until they acknowledge', () => {
    expect(watchingLine({ watching: 'nobody', watchers: [] })).toBe('Nobody was asked to watch.');
    expect(watchingLine({ watching: 'waiting', watchers: [{ name: 'Jules', state: 'requested' }] })).toBe('Waiting for someone to watch.');
    expect(watchingLine({ watching: 'watched', watchers: [{ name: 'Jules', state: 'acknowledged' }, { name: 'Pat', state: 'requested' }] })).toBe('Watched by Jules.');
  });
});

describe('positionLine', () => {
  const p = { lat: 10.5, lng: 20.25, accuracyM: 12, at: '2026-12-23T10:00:00Z', live: true };
  const spot = `${(10.5).toFixed(5)}, ${(20.25).toFixed(5)}`;
  it('says now for a fresh reading', () => {
    expect(positionLine(p, () => '10:00')).toBe(`Where they are now: ${spot}, within about 12 metres, as of 10:00.`);
  });
  it('calls an older reading the last known one and never says why', () => {
    const line = positionLine({ ...p, live: false }, () => '09:50');
    expect(line).toBe(`Last known position: ${spot}, within about 12 metres, from 09:50. They may be somewhere else now.`);
    expect(line).not.toMatch(/zone|hidden|private/i);
  });
});

describe('callLinkFor and directionsHref', () => {
  const cards = [
    { member: 'm9', details: [{ kind: 'email', value: 'a@example.test' }] },
    { member: 'm2', details: [{ kind: 'address', value: 'Somewhere in the test group' }, { kind: 'phone', value: '(555) 010-0199' }] },
    { member: 'm3', details: [{ kind: 'phone', value: '+1 555 010 0123' }] },
  ];
  it('takes the first usable phone number on the card linked to that person', () => {
    expect(callLinkFor(cards, 'm2')).toBe('tel:5550100199');
    expect(callLinkFor(cards, 'm3')).toBe('tel:+15550100123');
  });
  it('gives nothing when the person has no linked card or no phone', () => {
    expect(callLinkFor(cards, 'm9')).toBe('');
    expect(callLinkFor(cards, 'm404')).toBe('');
    expect(phoneHref('call me')).toBe('');
  });
  it('builds a geo link with no outside address', () => {
    const lat = 10.5;
    const lng = 20.25;
    const pair = `${lat.toFixed(5)},${lng.toFixed(5)}`;
    expect(directionsHref({ lat, lng })).toBe(`geo:${pair}?q=${pair}`);
  });
});

describe('distanceWords and the SOS line with a distance', () => {
  it('uses miles in the United States and the United Kingdom and kilometres elsewhere', () => {
    expect(distanceWords(500, 'en-US')).toBe('0.3 miles');
    expect(distanceWords(1609, 'en-GB')).toBe('1 mile');
    expect(distanceWords(500, 'de-DE')).toBe('500 metres');
    expect(distanceWords(2300, 'fr-FR')).toBe('2.3 km');
    expect(distanceWords(120, 'en-US')).toBe('400 feet');
    expect(distanceWords(2300, 'en')).toBe('2.3 km');
  });
  it('adds the distance only for someone on the way, and says close when they are', () => {
    const base = { name: 'Casey', state: 'sent' as const, response: 'on_my_way', etaMin: 10 };
    expect(sosRecipientLine({ ...base, distanceM: 1500 }, 'en')).toBe('Casey: Sent, on the way, about 10 minutes, about 1.5 km away');
    expect(sosRecipientLine({ ...base, close: true }, 'en')).toBe('Casey: Sent, on the way, about 10 minutes, close by now');
    expect(sosRecipientLine({ ...base, response: 'seen', distanceM: 1500 }, 'en')).toBe('Casey: Sent, has seen it');
  });
});
