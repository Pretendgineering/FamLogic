import { describe, expect, it } from 'vitest';
import { kindTab, tabs, toLocalInput, toServerTime } from './kinds';
import { newChangeId } from '../lib/ids';

describe('tabs', () => {
  it('are in the order the spec fixes', () => {
    expect(tabs.map((t) => t.id)).toEqual(['tasks', 'checklists', 'chores', 'routines']);
  });
  it('each kind lands on its own tab', () => {
    expect(kindTab).toEqual({ single: 'tasks', checklist: 'checklists', chore: 'chores', routine: 'routines' });
  });
});

describe('times', () => {
  it('round-trips a local time through the server format', () => {
    const iso = toServerTime('2026-12-25T09:30');
    expect(iso).toMatch(/^2026-12-2\dT\d\d:30:00Z$/);
    expect(toLocalInput(iso)).toBe('2026-12-25T09:30');
  });
  it('treats blank and nonsense as no date', () => {
    expect(toServerTime('')).toBe('');
    expect(toServerTime('soon')).toBe('');
    expect(toLocalInput('')).toBe('');
  });
});

describe('change ids', () => {
  it('are different each time', () => {
    expect(newChangeId()).not.toBe(newChangeId());
  });
});
