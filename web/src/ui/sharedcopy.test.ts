/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest';

// Empty-state lines for screens that exist on both web and Android are written once and kept the
// same. Each line below is in the web source and in the Android source today; if one side is
// reworded, this fails until the other follows (or the line is taken off the list on purpose,
// because the two screens stopped being the same screen). Add a line here when a new screen that
// exists on both clients gets its empty state. docs/agents/Copy.md says how they are written.
const web = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts', '!../**/*.gen.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const android = import.meta.glob(['../../../android/**/src/main/**/*.kt', '!../../../android/**/build/**'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const webSource = Object.values(web).join('\n');
const androidSource = Object.values(android).join('\n');

const sharedLines: string[] = [
  "No boards yet. Make one below.",
  "No calendars yet. Make one first: events belong to a calendar, and its colour tells them apart.",
  "No checklists yet.",
  "No contacts were found in that file.",
  "No contacts yet. Add the vet, the plumber, the neighbour, or bring them in from a phone contacts file.",
  "No jobs for this topic.",
  "No meetings yet. Plan one with a few topics, then click through them together.",
  "No minutes were written.",
  "No notices right now",
  "No profiles yet. Add one for each person, including anyone who does not use the app.",
  "No recipes yet. Save the ones the family cooks again and again.",
  "No rewards yet. A grown-up can add some.",
  "No rewards yet. Add one for the family to work towards.",
  "No routines yet.",
  "No routines yet. A grown-up can make some.",
  "No routines yet. Make one for mornings, after school or bedtime.",
  "No service logged yet.",
  "No timelines yet. Lay out a day in blocks, then give it to the people or screens that follow it.",
  "No timers yet. Make one for the pasta, the homework or a lap around the garden.",
  "No tools are on yet.",
  "Nothing coming up in the next month.",
  "Nothing finished yet.",
  "Nothing here yet.",
  "Nothing here yet. Add the house, the car or an appliance to keep its service history and see what is due.",
  "Nothing is running. Start a routine below, or wait for its time.",
  "Nothing is shared on this card right now.",
  "Nothing is waiting.",
  "Nothing on the card yet. Choose what a driver sees offline and what prints for the glovebox.",
  "Nothing planned yet.",
  "Nothing planned.",
  "Nothing recorded.",
  "Nothing recorded. Add registration, insurance, a warranty or an inspection to be reminded before it runs out.",
  "Nothing to buy yet. Plan a meal with a recipe to see what it needs.",
  "Nothing to do right now. Set up a chore with New chore.",
  "Nothing to do. Add a task above.",
  "Nothing unread",
  "Nothing yet. Stars from finished chores show up here.",
];

describe('shared empty-state lines', () => {
  it('is not empty', () => {
    expect(sharedLines.length).toBeGreaterThan(30);
  });
  it.each(sharedLines)('%s', (line) => {
    expect(webSource, 'web').toContain(line);
    expect(androidSource, 'android').toContain(line);
  });
});
