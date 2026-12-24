import { describe, expect, it, vi } from 'vitest';
import { defaultPrefs, leftWedge, playCues, prefsKey, readGuidedPrefs, saveGuidedPrefs } from './cues';

describe('guided clock choices', () => {
  it('starts with the ring and a visual note, sound and touch off', () => {
    expect(readGuidedPrefs(undefined)).toEqual(defaultPrefs);
    expect(defaultPrefs).toEqual({ clock: 'ring', visual: true, sound: false, touch: false });
  });
  it('keeps what was saved and ignores anything odd one choice at a time', () => {
    const store = { getItem: (k: string) => (k === prefsKey ? JSON.stringify({ clock: 'face', sound: true, touch: 'yes', visual: 3 }) : null) };
    expect(readGuidedPrefs(store)).toEqual({ clock: 'face', visual: true, sound: true, touch: false });
    expect(readGuidedPrefs({ getItem: () => 'not json' })).toEqual(defaultPrefs);
  });
  it('saves and tolerates a device that cannot save', () => {
    const set = vi.fn();
    saveGuidedPrefs({ setItem: set }, { clock: 'bar', visual: false, sound: true, touch: true });
    expect(JSON.parse(set.mock.calls[0][1])).toEqual({ clock: 'bar', visual: false, sound: true, touch: true });
    expect(() => saveGuidedPrefs({ setItem: () => { throw new Error('full'); } }, defaultPrefs)).not.toThrow();
  });
});

describe('leftWedge', () => {
  it('is nothing when the time is all used and the whole disc when none is', () => {
    expect(leftWedge(1, 50, 50, 40)).toBe('');
    expect(leftWedge(0, 50, 50, 40)).toContain('A 40 40');
  });
  it('sweeps from twelve o clock round to the time used, the long way while more than half is left', () => {
    expect(leftWedge(0.25, 50, 50, 40)).toBe('M 50 50 L 90.00 50.00 A 40 40 0 1 1 50 10 Z');
    expect(leftWedge(0.75, 50, 50, 40)).toBe('M 50 50 L 10.00 50.00 A 40 40 0 0 1 50 10 Z');
  });
});

describe('playCues', () => {
  it('plays only what was chosen', () => {
    const vibrate = vi.fn(() => true);
    const beep = vi.fn();
    playCues({ clock: 'ring', visual: true, sound: false, touch: false }, { vibrate, beep });
    expect(vibrate).not.toHaveBeenCalled();
    expect(beep).not.toHaveBeenCalled();
    playCues({ clock: 'ring', visual: true, sound: true, touch: true }, { vibrate, beep });
    expect(vibrate).toHaveBeenCalledOnce();
    expect(beep).toHaveBeenCalledOnce();
  });
  it('skips what the device lacks', () => {
    expect(() => playCues({ clock: 'ring', visual: true, sound: true, touch: true }, {})).not.toThrow();
  });
});
