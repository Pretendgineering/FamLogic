import { describe, expect, it } from 'vitest';
import { destinations, fromHash, toHash } from './sections';

describe('sections', () => {
  it('keeps the Android order and names for the shared destinations', () => {
    const shared = destinations.map((d) => d.label).filter((l) => l !== 'Calendar');
    expect(shared).toEqual(['Home', 'Tasks', 'Groups']);
  });
  it('round-trips a destination through the hash', () => {
    for (const d of destinations) expect(fromHash(toHash(d.id))).toBe(d.id);
  });
  it('falls back to Home for anything unknown, empty or a join link', () => {
    for (const h of ['', '#', '#/', '#/nope', '#/join/abc']) expect(fromHash(h)).toBe('home');
  });
  it('ignores what follows the destination', () => {
    expect(fromHash('#/tasks/chores')).toBe('tasks');
    expect(fromHash('#/calendar?day=2026-12-22')).toBe('calendar');
  });
});
