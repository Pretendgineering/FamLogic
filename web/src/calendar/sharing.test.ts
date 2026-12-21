import { describe, expect, it } from 'vitest';
import { draftOf, effectiveText, rulesOf } from './sharing';

describe('calendar sharing choices', () => {
  it('turns rules into choices and back without losing anything', () => {
    const rules = [
      { member: '*', level: 'contribute' as const },
      { member: 'm_a', level: 'manage' as const },
      { member: 'm_b', noAccess: true },
      { member: 'm_c', custom: ['view' as const, 'add_items' as const] },
    ];
    const { draft, custom } = draftOf(rules);
    expect(draft).toEqual({ everyone: 'contribute', people: { m_a: 'manage', m_b: 'none', m_c: 'custom' } });
    expect(rulesOf(draft, custom)).toEqual(rules);
  });

  it('leaves out rows that follow everyone, and an unshared everyone', () => {
    expect(rulesOf({ everyone: 'none', people: { m_a: 'inherit', m_b: 'view' } })).toEqual([{ member: 'm_b', level: 'view' }]);
  });

  it('says what a person ends up with: their own choice beats the one for everyone', () => {
    const d = { everyone: 'edit' as const, people: { m_a: 'view' as const, m_b: 'none' as const, m_c: 'inherit' as const } };
    expect(effectiveText(d, 'm_a')).toBe('View');
    expect(effectiveText(d, 'm_b')).toBe('No access');
    expect(effectiveText(d, 'm_c')).toBe('Edit');
    expect(effectiveText(d, 'm_d')).toBe('Edit');
    expect(effectiveText({ everyone: 'none', people: {} }, 'm_d')).toBe('No access');
  });
});
