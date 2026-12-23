import { describe, expect, it } from 'vitest';
import { alertLine, minutesToTime, timeToMinutes } from './words';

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
});
