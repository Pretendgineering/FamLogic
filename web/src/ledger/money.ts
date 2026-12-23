// Money in the Budget screen is a whole number of minor units (cents) and never a float. These helpers turn
// what a person types into that number, and back into words, without doing arithmetic on fractions.

/** Largest amount the server accepts, in minor units. */
export const MAX_MINOR = 1_000_000_000_000_000;

/**
 * Reads "12", "12.5", "12,50", "-3.07" or "+4" as minor units for a currency with `digits` decimals.
 * Returns null for anything else: thousands separators, more decimals than the currency has, letters,
 * an empty box, or a number too large to keep exactly.
 */
export function parseMinor(text: string, digits: number): number | null {
  const t = text.trim().replace(/\s/g, '');
  const m = /^([+-]?)(\d+)(?:[.,](\d*))?$/.exec(t);
  if (!m) return null;
  const frac = m[3] ?? '';
  if (frac.length > digits) return null;
  const whole = m[2].replace(/^0+(?=\d)/, '');
  if (whole.length > 16) return null;
  const digitsText = whole + frac.padEnd(digits, '0');
  const n = Number(digitsText);
  if (!Number.isSafeInteger(n) || n > MAX_MINOR) return null;
  return m[1] === '-' ? -n : n;
}

/** Shows minor units as an amount in the currency, keeping every digit the currency has. */
export function formatMinor(minor: number, currency: string, digits: number): string {
  const neg = minor < 0;
  const abs = Math.abs(minor);
  const base = 10 ** digits;
  const whole = Math.floor(abs / base);
  const frac = abs % base;
  const wholeText = new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 }).format(whole);
  const text = digits > 0 ? `${wholeText}${decimalMark()}${String(frac).padStart(digits, '0')}` : wholeText;
  return `${neg ? '\u2212' : ''}${text} ${currency}`;
}

let mark: string | undefined;
function decimalMark(): string {
  if (!mark) mark = new Intl.NumberFormat(undefined, { minimumFractionDigits: 1 }).formatToParts(1.1).find((p) => p.type === 'decimal')?.value ?? '.';
  return mark;
}

/** An input value for an amount the person is editing: plain digits, a dot for the decimal. */
export function editableMinor(minor: number, digits: number): string {
  const neg = minor < 0;
  const abs = String(Math.abs(minor)).padStart(digits + 1, '0');
  const cut = abs.length - digits;
  const text = digits > 0 ? `${abs.slice(0, cut)}.${abs.slice(cut)}` : abs;
  return `${neg ? '-' : ''}${text}`;
}
