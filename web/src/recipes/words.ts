// Plain words for recipes.
import type { RecipeIngredient } from '../api/client';

/** "1.5", "200" and so on, without a trailing zero. */
export function amount(q: number | undefined): string {
  if (q === undefined) return '';
  const r = Math.round(q * 100) / 100;
  return String(r);
}

/** One ingredient line as it is read aloud: "200 g Pasta" or "Salt, to taste". */
export function line(g: RecipeIngredient): string {
  const qty = g.toTaste ? '' : [amount(g.quantity), g.unit ?? ''].filter(Boolean).join(' ');
  const base = qty ? `${qty} ${g.name}` : g.name;
  const extra = [g.toTaste ? 'to taste' : '', g.note ?? ''].filter(Boolean).join(', ');
  return extra ? `${base}, ${extra}` : base;
}

/** Parses the quantity box: blank is no quantity, a number is a number, anything else is -1. */
export function parseQuantity(text: string): number | undefined | -1 {
  const t = text.trim();
  if (t === '') return undefined;
  const n = Number(t.replace(',', '.'));
  return Number.isFinite(n) && n >= 0 ? n : -1;
}

/** Splits the steps box into steps, one per line, ignoring blank lines. */
export function stepsFrom(text: string): string[] {
  return text.split('\n').map((x) => x.trim()).filter(Boolean);
}
