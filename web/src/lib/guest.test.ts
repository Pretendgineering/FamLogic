import { describe, expect, it } from 'vitest';
import { parseGuestToken, whenText } from './guest';

describe('guest links', () => {
  it('reads the secret from the hash', () => {
    expect(parseGuestToken('#/guest/gl_abc')).toBe('gl_abc');
    expect(parseGuestToken('#/guest/')).toBeNull();
    expect(parseGuestToken('#/join/abc')).toBeNull();
    expect(parseGuestToken('')).toBeNull();
  });
  it('says when in the event zone', () => {
    // 14:00 to 18:00 in London in June is 13:00 to 17:00 UTC.
    const t = whenText('2027-06-12T13:00:00Z', '2027-06-12T17:00:00Z', 'Europe/London', false, 'en-GB');
    expect(t).toContain('12 June 2027');
    expect(t).toContain('14:00');
    expect(t).toContain('18:00');
  });
  it('gives dates only for an all-day event', () => {
    const t = whenText('2027-06-11T23:00:00Z', '2027-06-13T23:00:00Z', 'Europe/London', true, 'en-GB');
    expect(t).toContain('12 June 2027');
    expect(t).toContain('13 June 2027');
    expect(t).not.toContain(':');
  });
  it('gives one date for a one-day all-day event', () => {
    const t = whenText('2027-06-11T23:00:00Z', '2027-06-12T23:00:00Z', 'Europe/London', true, 'en-GB');
    expect(t).toContain('12 June 2027');
    expect(t).not.toContain(' to ');
  });
});
