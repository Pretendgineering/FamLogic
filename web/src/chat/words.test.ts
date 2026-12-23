import { describe, expect, it } from 'vitest';
import { conversationName, sealedStatement, sentAt, supervisedLine } from './words';

describe('chat words', () => {
  it('names a conversation by who else is in it', () => {
    const ps = [{ membershipId: 'm1', name: 'Pat' }, { membershipId: 'm2', name: 'Sam' }];
    expect(conversationName({ kind: 'direct', title: '', participants: ps }, 'm1')).toBe('Sam');
    expect(conversationName({ kind: 'multi', title: 'Trip', participants: ps }, 'm1')).toBe('Trip');
    expect(conversationName({ kind: 'channel', title: '', participants: ps }, 'm1')).toBe('Everyone');
  });
  it('says plainly that supervision is on and by whom, and when it is read-only', () => {
    expect(supervisedLine({ supervised: false, supervisedBy: [], viaSupervision: false })).toBe('');
    expect(supervisedLine({ supervised: true, supervisedBy: ['Jules'], viaSupervision: false })).toContain('Jules can read messages sent while it is on');
    expect(supervisedLine({ supervised: true, supervisedBy: ['Jules'], viaSupervision: true })).toContain('cannot write');
  });
  it('does not claim end-to-end encryption', () => {
    expect(sealedStatement).toContain('not end-to-end encrypted');
    expect(sealedStatement).toContain('audit');
    expect(sentAt('2026-12-23T10:05:00.000Z')).toBe('2026-12-23 10:05 UTC');
  });
});
