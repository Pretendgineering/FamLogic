import { describe, expect, it } from 'vitest';
import { cardStatus, careLink, expiresIn, parseCareSecret, templates } from './care';

describe('care links', () => {
  it('keep the secret in the hash and read it back', () => {
    const link = careLink('https://home.example', 'cc_ab-_c');
    expect(link).toBe('https://home.example/#/care/cc_ab-_c');
    expect(parseCareSecret(new URL(link).hash)).toBe('cc_ab-_c');
  });
  it('ignore other addresses', () => {
    expect(parseCareSecret('#/tasks')).toBeNull();
    expect(parseCareSecret('#/care/')).toBeNull();
    expect(parseCareSecret('')).toBeNull();
  });
});

describe('templates and status', () => {
  it('never start with gift ideas ticked', () => {
    expect(templates.every((t) => !t.kinds.includes('gifts'))).toBe(true);
  });
  it('expire in the future', () => {
    const now = new Date('2026-12-22T00:00:00Z');
    expect(expiresIn(2, now)).toBe('2026-12-24T00:00:00.000Z');
  });
  it('say where a card stands', () => {
    const now = new Date('2026-12-22T00:00:00Z');
    expect(cardStatus({ live: true, revokedAt: '', expiresAt: '2026-12-22T05:00:00Z' }, now)).toBe('Works for 5 more hours');
    expect(cardStatus({ live: true, revokedAt: '', expiresAt: '2026-12-26T00:00:00Z' }, now)).toBe('Works for 4 more days');
    expect(cardStatus({ live: false, revokedAt: '', expiresAt: '2026-12-21T00:00:00Z' }, now)).toBe('Expired');
    expect(cardStatus({ live: false, revokedAt: '2026-12-21T00:00:00Z', expiresAt: '2026-12-25T00:00:00Z' }, now)).toBe('Stopped');
  });
});
