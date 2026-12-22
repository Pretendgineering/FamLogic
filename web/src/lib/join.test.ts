import { describe, expect, it } from 'vitest';
import { joinLink, parseJoinToken } from './join';

describe('invitation links', () => {
  it('round-trips a token', () => {
    const link = joinLink('http://home:8090', 'fli_abc-DEF_123');
    expect(link).toBe('http://home:8090/#/join/fli_abc-DEF_123');
    expect(parseJoinToken(new URL(link).hash)).toBe('fli_abc-DEF_123');
  });
  it('ignores other hashes and empty tokens', () => {
    expect(parseJoinToken('')).toBeNull();
    expect(parseJoinToken('#/tasks')).toBeNull();
    expect(parseJoinToken('#/join/')).toBeNull();
    expect(parseJoinToken('#/join/%20')).toBeNull();
  });
});
