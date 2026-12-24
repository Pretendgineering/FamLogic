import { describe, expect, it } from 'vitest';
import type { HealthEntry } from '../api/client';
import { figure, fromLocalInput, gapFields, gapMinutes, gapWords, headline, localInput, minutesWords, nearDose, sectionWords, sleepWords, whoReads } from './words';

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

describe('time between doses', () => {
  it('is only ever what the person typed', () => {
    expect(gapWords(0)).toBe('No time between doses set');
    expect(gapWords(240)).toBe('At least 4 hours between doses');
    expect(gapWords(60)).toBe('At least 1 hour between doses');
    expect(gapWords(90)).toBe('At least 1 h 30 min between doses');
    expect(gapWords(45)).toBe('At least 45 minutes between doses');
  });
  it('reads hours or minutes and refuses what is not a number', () => {
    expect(gapMinutes('', 'hours')).toBe(0);
    expect(gapMinutes('4', 'hours')).toBe(240);
    expect(gapMinutes('1,5', 'hours')).toBe(90);
    expect(gapMinutes('45', 'minutes')).toBe(45);
    expect(gapMinutes('45.5', 'minutes')).toBe(-1);
    expect(gapMinutes('-1', 'hours')).toBe(-1);
    expect(gapMinutes('soon', 'hours')).toBe(-1);
    expect(gapMinutes('200', 'hours')).toBe(-1);
  });
  it('shows stored minutes back the way they were typed', () => {
    expect(gapFields(240)).toEqual({ amount: '4', unit: 'hours' });
    expect(gapFields(90)).toEqual({ amount: '90', unit: 'minutes' });
    expect(gapFields(0)).toEqual({ amount: '', unit: 'hours' });
  });
  it('finds a dose taken nearer than the gap, and ignores a skipped one', () => {
    const doses = [{ at: '2026-12-23T06:00:00Z', outcome: 'taken' }, { at: '2026-12-23T08:30:00Z', outcome: 'skipped' }];
    expect(nearDose(doses, '2026-12-23T08:30:00Z', 240)).toEqual({ at: '2026-12-23T06:00:00Z', mins: 150 });
    expect(nearDose(doses, '2026-12-23T10:00:00Z', 240)).toBeNull();
    expect(nearDose(doses, '2026-12-23T07:00:00Z', 0)).toBeNull();
  });
});

describe('who can read', () => {
  it('names sections in plain words', () => {
    expect(sectionWords(['medicines'])).toBe('medicines');
    expect(sectionWords(['sleep', 'water'])).toBe('water and sleep');
    expect(sectionWords(['measure', 'water', 'sleep'])).toBe('measurements, water and sleep');
    expect(sectionWords(['measure', 'water', 'sleep', 'medicines', 'conditions'])).toBe('everything');
  });
  it('says only you when nobody is named, and names each carer otherwise', () => {
    const n = (id: string) => (id === 'r' ? 'Robin' : 'Someone');
    expect(whoReads([], n)[0]).toMatch(/^Only you/);
    expect(whoReads([{ mine: false, carer: 'x', sections: ['water'] }], n)[0]).toMatch(/^Only you/);
    expect(whoReads([{ mine: true, carer: 'r', sections: ['medicines'], endsOn: '2027-01-02' }], n)).toEqual(['Robin can read your medicines until 2027-01-02.']);
  });
});
