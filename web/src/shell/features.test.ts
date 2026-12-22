import { describe, expect, it } from 'vitest';
import { featureFromHash, featureHash, features, visibleFeatures } from './features';

const ids = (v: Parameters<typeof visibleFeatures>[0]) => visibleFeatures(v).map((f) => f.id);

describe('Groups features', () => {
  it('shows a Group Admin everything except the server console', () => {
    const got = ids({ isGroupAdmin: true, serverAdmin: false, viewable: new Set() });
    expect(got).toContain('vault');
    expect(got).toContain('tools');
    expect(got).not.toContain('server');
  });
  it('shows a Server Admin the server console', () => {
    expect(ids({ isGroupAdmin: false, serverAdmin: true, viewable: new Set() })).toContain('server');
  });
  it('hides what the server does not let a member view, and the vault', () => {
    const got = ids({ isGroupAdmin: false, serverAdmin: false, viewable: new Set(['meals', 'recipes']) });
    expect(got).toEqual(expect.arrayContaining(['people', 'meals', 'recipes', 'contacts', 'appearance']));
    expect(got).not.toContain('tools');
    expect(got).not.toContain('pantry');
    expect(got).not.toContain('vault');
  });
  it('round trips a hash and ignores unknown names', () => {
    for (const f of features) expect(featureFromHash(featureHash(f.id))).toBe(f.id);
    expect(featureFromHash('#/groups')).toBeNull();
    expect(featureFromHash('#/groups/nope')).toBeNull();
    expect(featureFromHash('#/tasks')).toBeNull();
  });
});
