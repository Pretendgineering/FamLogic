import { describe, expect, it } from 'vitest';
import type { Tool } from '../api/client';
import { shortcutNote, toolCount, whatItDoes } from './words';

const t = (o: Partial<Tool> = {}): Tool => ({ id: 'timers', label: 'Timers', description: '', available: true, enabled: false, hidden: false, ...o });

describe('tool words', () => {
  it('says what a switch does and to whom', () => {
    expect(whatItDoes(t({ available: false }), true)).toBe('Still being built.');
    expect(whatItDoes(t({ enabled: true }), true)).toContain('stops Timers for all of them');
    expect(whatItDoes(t({ enabled: true }), false)).toBe('On for this group.');
    expect(whatItDoes(t(), false)).toContain('A Group Admin can switch it on');
  });
  it('says a hidden shortcut affects only me', () => {
    expect(shortcutNote(t({ hidden: true }))).toContain('Nobody else is affected');
    expect(shortcutNote(t())).toBe('');
  });
  it('counts', () => {
    expect(toolCount([t()])).toBe('No tools are on yet.');
    expect(toolCount([t({ enabled: true }), t({ enabled: true })])).toBe('2 tools are on.');
  });
});
