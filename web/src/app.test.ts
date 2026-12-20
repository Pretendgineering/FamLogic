import { expect, test } from 'vitest';
import { appName } from './app';

test('the app is called FamLogic', () => {
  expect(appName).toBe('FamLogic');
});
