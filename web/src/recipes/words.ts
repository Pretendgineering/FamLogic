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

/** Durations a step mentions, in seconds: "simmer for 10 minutes", "rest 1 hour", "30 sec". */
export function durationsIn(step: string): number[] {
  const out: number[] = [];
  const re = /(\d+(?:[.,]\d+)?)\s*(hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)\b/gi;
  for (const m of step.matchAll(re)) {
    const n = Number(m[1].replace(',', '.'));
    const u = m[2].toLowerCase();
    const secs = u.startsWith('h') ? n * 3600 : u.startsWith('m') ? n * 60 : n;
    if (secs >= 1 && secs <= 86400) out.push(Math.round(secs));
  }
  return out;
}

/** "10 minutes", "1 hour 30 minutes", "45 seconds". */
export function spokenDuration(secs: number): string {
  const h = Math.floor(secs / 3600);
  const m = Math.floor((secs % 3600) / 60);
  const s = secs % 60;
  const parts = [h ? `${h} ${h === 1 ? 'hour' : 'hours'}` : '', m ? `${m} ${m === 1 ? 'minute' : 'minutes'}` : '', !h && s ? `${s} ${s === 1 ? 'second' : 'seconds'}` : ''].filter(Boolean);
  return parts.join(' ') || '0 seconds';
}
