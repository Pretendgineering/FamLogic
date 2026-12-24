// Turns contracts/design/tokens.yaml into the web CSS and the Android constants.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';

const [src, cssOut, ktOut, tsOut] = process.argv.slice(2);
const t = parse(readFileSync(src, 'utf8'));
const camel = (s) => s.replace(/-(\w)/g, (_, c) => c.toUpperCase());

let css = '/* Generated from contracts/design/tokens.yaml. Do not edit. */\n';
const block = (sel, obj, fmt) =>
  `${sel} {\n${Object.entries(obj).map(([k, v]) => `  ${fmt(k, v)}`).join('\n')}\n}\n`;
const first = Object.keys(t.themes)[0];
const colours = (sel, vals) => block(sel, vals, (k, v) => `--c-${k}: ${v};`);
for (const [id, th] of Object.entries(t.themes))
  for (const scheme of ['light', 'dark'])
    css += colours(
      (id === first && scheme === 'light' ? ':root, ' : '') + `[data-theme="${id}"][data-scheme="${scheme}"]`,
      th[scheme]);
css += block(':root, [data-scheme="light"]', Object.fromEntries(Object.entries(t['event-colors']).map(([k, v]) => [k, v.light])), (k, v) => `--ev-${k}: ${v};`);
css += block('[data-scheme="dark"]', Object.fromEntries(Object.entries(t['event-colors']).map(([k, v]) => [k, v.dark])), (k, v) => `--ev-${k}: ${v};`);
css += ':root { color-scheme: light; }\n[data-scheme="dark"] { color-scheme: dark; }\n';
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
kt += '    /** Theme ids in display order, with the adult and the child name. */\n    val themeNames: List<Triple<String, String, String>> = listOf(\n';
kt += Object.entries(t.themes).map(([id, th]) => `        Triple("${id}", "${th.name.replace(/"/g, '\\"')}", "${th['child-name']}")`).join(',\n');
kt += '\n    )\n\n';
kt += '    /** Colours as 0xAARRGGBB, by theme id, then scheme, then token name. */\n    val themes: Map<String, Map<String, Map<String, Long>>> = mapOf(\n';
kt += Object.entries(t.themes).map(([id, th]) =>
  `        "${id}" to mapOf(\n` + ['light', 'dark'].map((sc) =>
    `            "${sc}" to mapOf(\n${Object.entries(th[sc]).map(([k, c]) => `                "${k}" to ${argb(c)}L`).join(',\n')}\n            )`).join(',\n') + '\n        )').join(',\n');
kt += '\n    )\n\n';
kt += '    /** Event colours as 0xAARRGGBB, by colour name, then scheme (light or dark). */\n    val eventColors: Map<String, Map<String, Long>> = mapOf(\n';
kt += Object.entries(t['event-colors']).map(([n, v]) => `        "${n}" to mapOf("light" to ${argb(v.light)}L, "dark" to ${argb(v.dark)}L)`).join(',\n');
kt += '\n    )\n\n';
kt += '    /** Sizes in dp or sp, by mode name then token name. */\n    val modes: Map<String, Map<String, Int>> = mapOf(\n';
kt += Object.entries(t.modes).map(([n, v]) =>
  `        "${n}" to mapOf(${Object.entries(v).map(([k, x]) => `"${k}" to ${x}`).join(', ')})`).join(',\n');
kt += '\n    )\n\n';
kt += '    /** Spacing steps in dp, keyed 1 to 5. */\n    val space: Map<Int, Int> = mapOf(' + Object.entries(t.space).map(([k, v]) => `${k} to ${v}`).join(', ') + ')\n\n';
kt += '    /** Corner radii in dp. */\n    val radius: Map<String, Int> = mapOf(' + Object.entries(t.radius).map(([k, v]) => `"${k}" to ${v}`).join(', ') + ')\n\n';
kt += `    const val MEDIUM_BREAKPOINT = ${t.breakpoints.medium}\n    const val WIDE_BREAKPOINT = ${t.breakpoints.wide}\n`;
kt += `    const val FEEDBACK_MS = ${t.motion['feedback-ms']}\n    const val PANEL_MS = ${t.motion['panel-ms']}\n}\n`;

let ts = '// Generated from contracts/design/tokens.yaml. Do not edit.\n';
ts += 'export const themeLabels: Record<string, string> = {\n' + Object.entries(t.themes).map(([id, th]) => `  ${id}: ${JSON.stringify(th.name)},`).join('\n') + '\n};\n';
ts += 'export const childThemeLabels: Record<string, string> = {\n' + Object.entries(t.themes).map(([id, th]) => `  ${id}: ${JSON.stringify(th['child-name'])},`).join('\n') + '\n};\n';
ts += 'export const themeNotes: Record<string, string> = {\n' + Object.entries(t.themes).map(([id, th]) => `  ${id}: ${JSON.stringify(th.description ?? '')},`).join('\n') + '\n};\n';
// Three colours per theme in its light scheme, for the picker's swatch: background, accent and secondary.
ts += 'export const themeSwatches: Record<string, [string, string, string]> = {\n' + Object.entries(t.themes).map(([id, th]) => `  ${id}: [${JSON.stringify(th.light.surface)}, ${JSON.stringify(th.light.accent)}, ${JSON.stringify(th.light.secondary)}],`).join('\n') + '\n};\n';
for (const [f, s] of [[cssOut, css], [ktOut, kt], [tsOut, ts]]) {
  mkdirSync(path.dirname(f), { recursive: true });
  writeFileSync(f, s);
}
