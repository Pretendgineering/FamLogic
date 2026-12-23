import { describe, expect, it } from 'vitest';
import { wantedRecord, isSearchHash, kindLabel, isShortcut, queryFromHash, routeFor, searchHash, sections, type Hit } from './plan';

const hit = (module: string, id: string): Hit => ({ module, kind: 'x', id, title: id, link: `${module}/${id}`, groupId: 'g', groupName: 'Cedar' });

describe('search plan', () => {
  it('knows where each module opens', () => {
    expect(routeFor({ module: 'tasks' })).toBe('#/tasks');
    expect(routeFor({ module: 'tasks', id: 't1' })).toBe('#/tasks?task=t1');
    expect(routeFor({ module: 'calendar', kind: 'event', id: 'e 1' })).toBe('#/calendar?event=e%201');
    expect(routeFor({ module: 'calendar', kind: 'other', id: 'x' })).toBe('#/calendar');
    expect(wantedRecord('#/calendar?event=e1', 'event')).toBe('e1');
    expect(wantedRecord('#/calendar', 'event')).toBe('');
    expect(routeFor({ module: 'contacts' })).toBe('#/groups/contacts');
    expect(routeFor({ module: 'recipes', kind: 'recipe', id: 'r1' })).toBe('#/groups/recipes?recipe=r1');
    expect(routeFor({ module: 'contacts', kind: 'contact', id: 'c1' })).toBe('#/groups/contacts?contact=c1');
    expect(routeFor({ module: 'profiles', kind: 'pet', id: 'p1' })).toBe('#/groups/profiles');
    expect(routeFor({ module: 'unknown' })).toBe('#/home');
  });
  it('reads and writes the address', () => {
    expect(searchHash(' toyota ')).toBe('#/search?q=toyota');
    expect(searchHash('  ')).toBe('#/search');
    expect(queryFromHash('#/search?q=toyota%20oil')).toBe('toyota oil');
    expect(isSearchHash('#/search')).toBe(true);
    expect(isSearchHash('#/searching')).toBe(false);
  });
  it('groups hits by module in order', () => {
    const s = sections([hit('tasks', 'a'), hit('calendar', 'b'), hit('tasks', 'c')], { tasks: 'Tasks' });
    expect(s.map((x) => [x.label, x.hits.length])).toEqual([['Tasks', 2], ['calendar', 1]]);
  });
  it('the slash key opens search only outside a field', () => {
    const e = (target: unknown, extra = {}) => ({ key: '/', ctrlKey: false, metaKey: false, altKey: false, target, ...extra });
    expect(isShortcut(e({ tagName: 'DIV' }))).toBe(true);
    expect(isShortcut(e({ tagName: 'INPUT' }))).toBe(false);
    expect(isShortcut(e({ tagName: 'DIV', isContentEditable: true }))).toBe(false);
    expect(isShortcut(e({ tagName: 'DIV' }, { ctrlKey: true }))).toBe(false);
    expect(isShortcut({ ...e({ tagName: 'DIV' }), key: 'a' })).toBe(false);
  });
  it('says kinds in plain words', () => {
    expect(kindLabel('single')).toBe('Task');
    expect(kindLabel('pet')).toBe('Pet');
    expect(kindLabel('other')).toBe('other');
  });
});
