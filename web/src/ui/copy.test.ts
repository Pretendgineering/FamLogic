/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest';

// The words people read, on both clients. docs/agents/Copy.md says how empty and error lines are
// written; this keeps the parts that can be checked by a machine true in both the web and the
// Android source, so a screen written in a hurry cannot drift from the rest.
const web = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts', '!../**/*.gen.ts', '!../api/schema.gen.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const android = import.meta.glob(['../../../android/**/src/main/**/*.kt', '!../../../android/**/build/**', '!../../../android/**/generated/**'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const files = { ...web, ...android };

const lines = (): { where: string; text: string }[] =>
  Object.entries(files).flatMap(([path, src]) =>
    src.split('\n').map((text, i) => ({ where: `${path.replace(/^(\.\.\/)+/, '')}:${i + 1}`, text })).filter((l) => !/^\s*(\/\/|\*|\/\*)/.test(l.text)),
  );

const offenders = (re: RegExp) => lines().filter((l) => re.test(l.text)).map((l) => `${l.where}: ${l.text.trim().slice(0, 90)}`);

describe('copy on web and Android', () => {
  it('reads both source trees', () => {
    expect(Object.keys(web).length).toBeGreaterThan(50);
    expect(Object.keys(android).length).toBeGreaterThan(20);
  });

  it('has no apology, cuteness or please (plain words, no sorry)', () => {
    expect(offenders(/\b(Oops|Whoops|Uh[- ]oh|Sorry|Unfortunately|Please)\b/)).toEqual([]);
  });

  it('has no exclamation marks in what people read', () => {
    expect(offenders(/["'>][^"'<>\n]*[A-Za-z]![\s"'<]/)).toEqual([]);
  });

  it('has no emoji in interface text (emoji are people\'s own icons)', () => {
    expect(offenders(/[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B50}\u{2B06}\u{2705}\u{274C}\u{2764}]/u)).toEqual([]);
  });

  it('never leaves "Cannot reach the server." bare: it says what to do, or what still holds', () => {
    // "Cannot reach the server" alone is the card title; "... Check the connection and try again." is the line;
    // a screen that keeps working says what it kept ("Showing the last settings.").
    expect(offenders(/Cannot reach the server\.["'<`]/)).toEqual([]);
  });

  it('writes every empty line in the web as a sentence: a capital letter and a full stop', () => {
    expect(offenders(/<EmptyState what="([^A-Z"]|[^"]*[^."]")/)).toEqual([]);
  });

  it('writes failures as "Could not <verb> ..." and not with a contraction', () => {
    expect(offenders(/["'>]\s*(Couldn't|Can't|Won't|Didn't|Wasn't)\b/)).toEqual([]);
  });
});
