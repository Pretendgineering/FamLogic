import { describe, expect, it } from 'vitest';
import type { HealthEntry } from '../api/client';
import { figure, fromLocalInput, headline, localInput, minutesWords, sleepWords } from './words';

const e = (o: Partial<HealthEntry>): HealthEntry => ({ id: 'a', revision: 1, kind: 'measure', value: '72.50', unit: 'kg', at: '2026-12-23T08:00:00Z', source: 'manual', ...o });

describe('health words', () => {
  it('shows the value and unit exactly as typed', () => {
    expect(figure(e({ value: '72.50', unit: 'kg' }))).toBe('72.50 kg');
    expect(figure(e({ value: '73,0', unit: '' }))).toBe('73,0');
    expect(headline(e({ metric: 'blood_pressure', value: '120/80', unit: 'mmHg' }))).toBe('Blood pressure: 120/80 mmHg');
    expect(headline(e({ kind: 'water', value: '8', unit: 'oz' }))).toBe('Water: 8 oz');
  });
  it('names a custom metric as typed', () => {
    expect(headline(e({ metric: 'Peak flow', value: '400', unit: 'L/min' }))).toBe('Peak flow: 400 L/min');
  });
  it('says how long a sleep was', () => {
    expect(minutesWords(90)).toBe('1 h 30 min');
    expect(minutesWords(480)).toBe('8 hours');
    expect(minutesWords(45)).toBe('45 minutes');
    expect(sleepWords(e({ kind: 'sleep', startedAt: '2026-12-23T00:00:00Z', at: '2026-12-23T07:30:00Z', quality: 4, value: '', unit: '' }))).toBe('Sleep, 7 h 30 min, quality 4 of 5');
    expect(sleepWords(e({ kind: 'sleep', startedAt: '2026-12-23T13:00:00Z', at: '2026-12-23T13:45:00Z', nap: true }))).toBe('Nap, 45 minutes');
  });
  it('round-trips a local time', () => {
    const iso = '2026-12-23T08:15:00.000Z';
    expect(fromLocalInput(localInput(iso))).toBe(iso);
    expect(fromLocalInput('')).toBe('');
  });
});
