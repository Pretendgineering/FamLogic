import { expect, it } from 'vitest';
import { rememberFocus } from './focus';

it('returns focus to the opener', () => {
  let focused = false;
  const opener = { focus: () => (focused = true) } as unknown as Element;
  const restore = rememberFocus({ activeElement: opener });
  restore();
  expect(focused).toBe(true);
});
it('does nothing when nothing had focus', () => {
  expect(() => rememberFocus({ activeElement: null })()).not.toThrow();
});
