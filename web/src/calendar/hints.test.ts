import { describe, expect, it } from 'vitest';
import { hintText, hintsOn } from './hints';

const h = (o: object) => ({ kind: 'ride_open', eventId: 'e', occurrence: '', title: 'Soccer', start: new Date(2026, 11, 28, 16).toISOString(), ...o }) as never;
const name = (id: string) => (id === 'a' ? 'Jules' : 'Robin');

describe('hints', () => {
  it('plain sentences', () => {
    expect(hintText(h({ leg: 'pickup' }), name, 'a')).toBe('Soccer: nobody is driving the pickup yet');
    expect(hintText(h({ kind: 'ride_asked', leg: 'dropoff', member: 'a' }), name, 'a')).toBe('Soccer: you have been asked to drive the drop-off and have not answered');
    expect(hintText(h({ kind: 'ride_asked', leg: 'dropoff', member: 'b' }), name, 'a')).toBe('Soccer: Robin has been asked to drive the drop-off and has not answered');
    expect(hintText(h({ kind: 'driver_busy', leg: 'pickup', member: 'b', other: 'Dentist' }), name, 'a')).toBe('Soccer: Robin is driving the pickup while they are at Dentist');
    expect(hintText(h({ kind: 'driver_busy', leg: 'pickup', member: 'a', other: 'Dentist' }), name, 'a')).toBe('Soccer: You are driving the pickup while you are at Dentist');
    expect(hintText(h({ kind: 'routine_clash', member: 'b', other: 'Bedtime' }), name, 'a')).toBe('Soccer: Bedtime is due while Robin is there');
  });
  it('picks the hints of one day', () => {
    const list = [h({}), h({ start: new Date(2026, 11, 29, 9).toISOString() })];
    expect(hintsOn(list, '2026-12-28')).toHaveLength(1);
  });
});
