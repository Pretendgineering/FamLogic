import { describe, expect, it } from 'vitest';
import type { Layout } from './grid';
import { MAX_PAGE_NAME, pageLabel, withPageName } from './pages';

const base: Layout = { columns: 4, pageRows: 6, items: [] };

describe('named Home pages', () => {
  it('reads an unnamed page as Page N', () => {
    expect(pageLabel(undefined, 0)).toBe('Page 1');
    expect(pageLabel(['', 'Kitchen'], 0)).toBe('Page 1');
    expect(pageLabel(['', 'Kitchen'], 1)).toBe('Kitchen');
    expect(pageLabel(['Today'], 2)).toBe('Page 3');
  });
  it('renames a page, keeping places and dropping trailing blanks', () => {
    const a = withPageName(base, 2, ' Kitchen ');
    expect(a.pageNames).toEqual(['', '', 'Kitchen']);
    const b = withPageName(a, 0, 'Today');
    expect(b.pageNames).toEqual(['Today', '', 'Kitchen']);
    const c = withPageName(withPageName(b, 2, ''), 0, '');
    expect(c.pageNames).toBeUndefined();
  });
  it('does not change the layout it was given', () => {
    const a = withPageName(base, 0, 'Today');
    expect(base.pageNames).toBeUndefined();
    expect(a).not.toBe(base);
  });
  it('limits the name length and the page count', () => {
    expect(withPageName(base, 0, 'x'.repeat(100)).pageNames?.[0].length).toBe(MAX_PAGE_NAME);
    expect(withPageName(base, 20, 'late')).toBe(base);
  });
});
