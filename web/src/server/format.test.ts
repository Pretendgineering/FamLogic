import { expect, test } from 'vitest';
import { ago, bytes, uptime } from './format';

test('sizes read plainly', () => {
  expect(bytes(500)).toBe('1 KB');
  expect(bytes(5 * 1024 * 1024)).toBe('5 MB');
  expect(bytes(3.5 * 1024 ** 3)).toBe('3.5 GB');
});

test('times read plainly', () => {
  const now = new Date('2026-12-22T12:00:00Z');
  expect(ago('2026-12-22T11:59:30Z', now)).toBe('just now');
  expect(ago('2026-12-22T09:00:00Z', now)).toBe('3 hours ago');
  expect(ago('2026-12-19T12:00:00Z', now)).toBe('3 days ago');
  expect(uptime(90061)).toBe('1 d 1 h');
  expect(uptime(125)).toBe('2 min');
});
