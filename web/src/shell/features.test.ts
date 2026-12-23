import { describe, expect, it } from 'vitest';
import { assetFromHash, assetLink, featureFromHash, featureHash, features, groupedFeatures, visibleFeatures } from './features';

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
  it('lists Cameras only for a Group Admin or someone who may see a camera', () => {
    expect(ids({ isGroupAdmin: false, serverAdmin: false, viewable: new Set() })).not.toContain('cameras');
    expect(ids({ isGroupAdmin: false, serverAdmin: false, viewable: new Set(), hasCameras: false })).not.toContain('cameras');
    expect(ids({ isGroupAdmin: false, serverAdmin: false, viewable: new Set(), hasCameras: true })).toContain('cameras');
    expect(ids({ isGroupAdmin: true, serverAdmin: false, viewable: new Set() })).toContain('cameras');
  });
  it('round trips a hash and ignores unknown names', () => {
    for (const f of features) expect(featureFromHash(featureHash(f.id))).toBe(f.id);
    expect(featureFromHash('#/groups')).toBeNull();
    expect(featureFromHash('#/groups/nope')).toBeNull();
    expect(featureFromHash('#/tasks')).toBeNull();
  });
});

describe('asset links', () => {
  it('round-trip, and name nothing else', () => {
    const url = assetLink('http://home.example:8090', 'g 1', 'a/2');
    const hash = url.slice(url.indexOf('#'));
    expect(featureFromHash(hash)).toBe('maintenance');
    expect(assetFromHash(hash)).toEqual({ groupId: 'g 1', assetId: 'a/2' });
  });
  it('are ignored when they are not an asset link', () => {
    expect(assetFromHash('#/groups/maintenance')).toBeNull();
    expect(assetFromHash('#/groups/pantry?group=g1&asset=a1')).toBeNull();
    expect(assetFromHash('#/groups/maintenance?asset=a1')).toBeNull();
  });
});

describe('Groups headings', () => {
  it('puts every feature under one heading and drops empty headings', () => {
    const everyone = visibleFeatures({ isGroupAdmin: true, serverAdmin: true, viewable: new Set() });
    const grouped = groupedFeatures(everyone);
    expect(grouped.map((h) => h.label)).toEqual(['Household', 'People', 'Safety and screens', 'You and this server']);
    expect(grouped.flatMap((h) => h.items).length).toBe(everyone.length);
    const plain = groupedFeatures(visibleFeatures({ isGroupAdmin: false, serverAdmin: false, viewable: new Set() }));
    expect(plain.every((h) => h.items.length > 0)).toBe(true);
    expect(plain.flatMap((h) => h.items.map((f) => f.id))).not.toContain('vault');
  });
});
