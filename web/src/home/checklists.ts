// What the checklist tiles show: open lines only, in the order the list keeps.
import type { Task } from '../api/client';

export type ListView = { id: string; title: string; open: number; lines: string[]; revision: number; openItems: { id: string; text: string }[] };

const openLines = (t: Task) => t.items.filter((i) => !i.done).map((i) => i.text);

export function viewOf(t: Task): ListView {
  const lines = openLines(t);
  return { id: t.id, title: t.title, open: lines.length, lines, revision: t.revision, openItems: t.items.filter((i) => !i.done).map((i) => ({ id: i.id, text: i.text })) };
}

// The checklists that still have something to do, in the order the server gave.
export function openLists(tasks: Task[]): ListView[] {
  return tasks.filter((t) => t.kind === 'checklist' && t.status === 'open').map(viewOf).filter((v) => v.open > 0);
}

// The shopping list: the one the tile was set to, else the first checklist
// whose title mentions shopping or groceries, else the first checklist.
export function shoppingList(tasks: Task[], chosen: string): ListView | undefined {
  const lists = tasks.filter((t) => t.kind === 'checklist' && t.status === 'open');
  const pick = (chosen && lists.find((t) => t.id === chosen)) || lists.find((t) => /shop|grocer/i.test(t.title)) || lists[0];
  return pick ? viewOf(pick) : undefined;
}
