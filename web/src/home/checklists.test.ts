import { describe, expect, it } from 'vitest';
import type { Task } from '../api/client';
import { openLists, shoppingList } from './checklists';

const list = (id: string, title: string, items: [string, boolean][], status = 'open'): Task =>
  ({ id, title, kind: 'checklist', status, items: items.map(([text, done], i) => ({ id: `${id}${i}`, text, done })) }) as unknown as Task;

describe('checklist tiles', () => {
  const tasks = [
    list('a', 'Packing', [['Socks', true], ['Charger', true]]),
    list('b', 'Cedar groceries', [['Milk', false], ['Eggs', true], ['Rice', false]]),
    list('c', 'Garage', [['Sweep', false]]),
    { id: 'd', title: 'Call the plumber', kind: 'single', status: 'open', items: [] } as unknown as Task,
    list('e', 'Old list', [['Nothing', false]], 'done'),
  ];
  it('keeps only open checklists that still have open lines', () => {
    expect(openLists(tasks).map((v) => [v.id, v.open])).toEqual([['b', 2], ['c', 1]]);
  });
  it('picks the chosen list, then a shopping-looking title, then the first', () => {
    expect(shoppingList(tasks, 'c')?.title).toBe('Garage');
    expect(shoppingList(tasks, '')?.title).toBe('Cedar groceries');
    expect(shoppingList(tasks, 'gone')?.title).toBe('Cedar groceries');
    expect(shoppingList(tasks.filter((t) => t.id !== 'b'), '')?.title).toBe('Packing');
    expect(shoppingList([], '')).toBeUndefined();
  });
  it('lists only the open lines', () => {
    expect(shoppingList(tasks, 'b')?.lines).toEqual(['Milk', 'Rice']);
  });

  it('keeps the ids of the open lines, so a tile can tick one', () => {
    const v = openLists([list('b', 'Cedar groceries', [['Milk', false], ['Eggs', true], ['Rice', false]])])[0];
    expect(v.openItems).toEqual([{ id: 'b0', text: 'Milk' }, { id: 'b2', text: 'Rice' }]);
  });
});
