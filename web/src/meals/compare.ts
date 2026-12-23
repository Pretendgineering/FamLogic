// What changed between the recipe version a meal was planned with and the newest one, in plain words.
import type { Recipe, RecipeIngredient } from '../api/client';

const key = (i: RecipeIngredient) => i.name.trim().toLowerCase();
const amount = (i: RecipeIngredient) => (i.toTaste ? 'to taste' : `${i.quantity ?? ''}${i.quantity !== undefined && i.unit ? ' ' : ''}${i.unit ?? ''}`.trim());

/** One line for each difference, oldest version first. An empty list means nothing a cook would notice changed. */
export function recipeChanges(was: Recipe, now: Recipe): string[] {
  const out: string[] = [];
  if (was.title !== now.title) out.push(`Name: ${was.title} is now ${now.title}`);
  if (was.servings !== now.servings) out.push(`Serves ${now.servings} instead of ${was.servings}`);
  const before = new Map(was.ingredients.map((i) => [key(i), i]));
  const after = new Map(now.ingredients.map((i) => [key(i), i]));
  for (const [k, i] of after) {
    const old = before.get(k);
    if (!old) out.push(`New ingredient: ${i.name}${amount(i) ? `, ${amount(i)}` : ''}`);
    else if (amount(old) !== amount(i)) out.push(`${i.name}: ${amount(i) || 'no amount'} instead of ${amount(old) || 'no amount'}`);
  }
  for (const [k, i] of before) if (!after.has(k)) out.push(`Removed ingredient: ${i.name}`);
  const steps = Math.max(was.steps.length, now.steps.length);
  let changed = 0;
  for (let n = 0; n < steps; n++) if ((was.steps[n] ?? '') !== (now.steps[n] ?? '')) changed++;
  if (changed > 0) out.push(was.steps.length === now.steps.length ? `${changed} ${changed === 1 ? 'step' : 'steps'} reworded` : `Steps changed: ${was.steps.length} before, ${now.steps.length} now`);
  return out;
}
