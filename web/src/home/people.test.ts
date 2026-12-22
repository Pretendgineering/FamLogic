import { describe, expect, it } from 'vitest';
import type { Profile } from '../api/client';
import { badgeOf, people, ringOf, shownName } from './people';

const p = (o: Partial<Profile>): Profile => ({ id: 'x', name: 'Robin Cedar', preferredName: '', emoji: '', color: '', species: '', memorial: false, ...o }) as unknown as Profile;

describe('family members tile', () => {
  it('leaves out pets and remembered cards', () => {
    expect(people([p({ id: 'a' }), p({ id: 'b', species: 'Dog' }), p({ id: 'c', memorial: true })]).map((x) => x.id)).toEqual(['a']);
  });
  it('shows the name a person goes by, and their own icon or initial', () => {
    expect(shownName(p({ preferredName: 'Robbie' }))).toBe('Robbie');
    expect(shownName(p({}))).toBe('Robin Cedar');
    expect(badgeOf(p({ emoji: '🦊' }))).toBe('🦊');
    expect(badgeOf(p({ preferredName: 'robbie' }))).toBe('R');
  });
  it('only trusts a plain hex colour', () => {
    expect(ringOf(p({ color: '#3366cc' }))).toBe('#3366cc');
    expect(ringOf(p({ color: 'red;background:url(x)' }))).toBe('');
  });
});
