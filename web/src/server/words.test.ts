import { describe, expect, it } from 'vitest';
import { auditLabel, auditStatement } from './words';

describe('audit words', () => {
  it('reads known actions plainly and leaves others as stored', () => {
    expect(auditLabel('elevation.started')).toBe('Turned on Server Admin Mode');
    expect(auditLabel('something.new')).toBe('something.new');
    expect(auditLabel('chat.supervised.read')).toBe('Read a supervised conversation');
  });
  it('says what the chain cannot do', () => {
    expect(auditStatement).toContain('cannot stop someone who controls');
  });
});
