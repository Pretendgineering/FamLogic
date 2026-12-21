// Turns contracts/design/tokens.yaml into the web CSS and the Android constants.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';

const [src, cssOut, ktOut] = process.argv.slice(2);
const t = parse(readFileSync(src, 'utf8'));
const camel = (s) => s.replace(/-(\w)/g, (_, c) => c.toUpperCase());

let css = '/* Generated from contracts/design/tokens.yaml. Do not edit. */\n';
const block = (sel, obj, fmt) =>
  `${sel} {\n${Object.entries(obj).map(([k, v]) => `  ${fmt(k, v)}`).join('\n')}\n}\n`;
const colours = (theme) => block(theme.sel, theme.vals, (k, v) => `--c-${k}: ${v};`);
css += colours({ sel: ':root, [data-theme="light"]', vals: t.themes.light });
for (const name of Object.keys(t.themes).filter((n) => n !== 'light'))
  css += colours({ sel: `[data-theme="${name}"]`, vals: t.themes[name] });
const sizes = (m) => block(
  m === 'standard' ? ':root, [data-mode="standard"]' : `[data-mode="${m}"]`,
  t.modes[m], (k, v) => `--${k}: ${v}px;`);
css += sizes('standard') + sizes('easy');
css += block(':root', {
  ...Object.fromEntries(Object.entries(t.space).map(([k, v]) => [`s${k}`, v])),
}, (k, v) => `--${k}: ${v}px;`);
css += block(':root', t.radius, (k, v) => `--r-${k}: ${v}px;`);
css += block(':root', t.motion, (k, v) => `--${k}: ${v}ms;`);
css += '@media (prefers-reduced-motion: reduce) {\n  :root { --feedback-ms: 0ms; --panel-ms: 0ms; }\n}\n';

const argb = (hex) => '0xFF' + hex.slice(1).toUpperCase();
let kt = '// Generated from contracts/design/tokens.yaml. Do not edit.\npackage org.famlogic.core.design\n\n';
kt += 'object Tokens {\n';
kt += '    /** Colours as 0xAARRGGBB, by theme name then token name. */\n    val themes: Map<String, Map<String, Long>> = mapOf(\n';
kt += Object.entries(t.themes).map(([n, v]) =>
  `        "${n}" to mapOf(\n${Object.entries(v).map(([k, c]) => `            "${k}" to ${argb(c)}L`).join(',\n')}\n        )`).join(',\n');
kt += '\n    )\n\n';
kt += '    /** Sizes in dp or sp, by mode name then token name. */\n    val modes: Map<String, Map<String, Int>> = mapOf(\n';
kt += Object.entries(t.modes).map(([n, v]) =>
  `        "${n}" to mapOf(${Object.entries(v).map(([k, x]) => `"${k}" to ${x}`).join(', ')})`).join(',\n');
kt += '\n    )\n\n';
kt += `    const val MEDIUM_BREAKPOINT = ${t.breakpoints.medium}\n    const val WIDE_BREAKPOINT = ${t.breakpoints.wide}\n`;
kt += `    const val FEEDBACK_MS = ${t.motion['feedback-ms']}\n    const val PANEL_MS = ${t.motion['panel-ms']}\n}\n`;

for (const [f, s] of [[cssOut, css], [ktOut, kt]]) {
  mkdirSync(path.dirname(f), { recursive: true });
  writeFileSync(f, s);
}
