import { describe, expect, it } from 'vitest';
import type { Recipe } from '../api/client';
import { recipeChanges } from './compare';

const base = (over: Partial<Recipe>): Recipe => ({ id: 'r', ownerId: 'm', audience: 'group', rev: 1, latestRev: 2, title: 'Satay', servings: 4, canEdit: true, steps: ['Grill'], ingredients: [{ name: 'Chicken', quantity: 500, unit: 'g' }], ...over });

describe('recipeChanges', () => {
  it('says nothing when nothing a cook would notice changed', () => {
    expect(recipeChanges(base({}), base({ rev: 2 }))).toEqual([]);
  });
  it('names added, removed and re-measured ingredients and servings', () => {
    const now = base({ rev: 2, servings: 6, ingredients: [{ name: 'chicken', quantity: 750, unit: 'g' }, { name: 'Lime', quantity: 1 }] });
    expect(recipeChanges(base({}), now)).toEqual(['Serves 6 instead of 4', 'chicken: 750 g instead of 500 g', 'New ingredient: Lime, 1']);
    expect(recipeChanges(now, base({}))).toContain('Removed ingredient: Lime');
  });
  it('counts reworded steps and notices a different number of steps', () => {
    expect(recipeChanges(base({}), base({ steps: ['Grill hot'] }))).toEqual(['1 step reworded']);
    expect(recipeChanges(base({}), base({ steps: ['Grill', 'Rest'] }))).toEqual(['Steps changed: 1 before, 2 now']);
  });
  it('treats "to taste" as its own amount', () => {
    expect(recipeChanges(base({ ingredients: [{ name: 'Salt', quantity: 1, unit: 'tsp' }] }), base({ ingredients: [{ name: 'Salt', toTaste: true }] }))).toEqual(['Salt: to taste instead of 1 tsp']);
  });
});
