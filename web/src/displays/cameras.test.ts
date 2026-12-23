import { describe, expect, it } from 'vitest';
import { cameraCount, cameraSeconds } from './cameras';

describe('camera tile', () => {
  it('shows more cameras in a bigger tile', () => {
    expect(cameraCount(2, 2)).toBe(1);
    expect(cameraCount(4, 2)).toBe(2);
    expect(cameraCount(4, 4)).toBe(4);
  });
  it('never asks faster than every five seconds', () => {
    expect(cameraSeconds('10')).toBe(10);
    expect(cameraSeconds('1')).toBe(10);
    expect(cameraSeconds(undefined)).toBe(10);
    expect(cameraSeconds('60')).toBe(60);
    expect(cameraSeconds('9999')).toBe(300);
  });
});
