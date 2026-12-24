import { describe, expect, it } from 'vitest';
import type { HealthEntry } from '../api/client';
import { measureChart, measureOptions, sleepChart, waterChart } from './trends';

const e = (o: Partial<HealthEntry>): HealthEntry => ({ id: String(Math.random()), revision: 1, kind: 'measure', value: '', unit: '', at: '2026-12-01T08:00:00Z', source: 'manual', ...o }) as HealthEntry;

describe('trends', () => {
  it('draws a measurement in the unit of the newest reading and keeps what was typed', () => {
    const list = [e({ metric: 'weight', value: '160', unit: 'lb', at: '2026-11-01T08:00:00Z' }), e({ metric: 'weight', value: '72.5', unit: 'kg', at: '2026-11-20T08:00:00Z' }), e({ metric: 'weight', value: '72.10', unit: 'kg', at: '2026-12-01T08:00:00Z' })];
    const c = measureChart(list, 'weight')!;
    expect(c.unit).toBe('kg');
    expect(c.series[0].points.map((p) => p.shown)).toEqual(['72.5', '72.10']);
  });
  it('splits a blood pressure into its two numbers and offers only what has two readings', () => {
    const list = [e({ metric: 'blood_pressure', value: '120/80', unit: 'mmHg' }), e({ metric: 'blood_pressure', value: '118/76', unit: 'mmHg', at: '2026-12-02T08:00:00Z' }), e({ metric: 'oxygen', value: '97', unit: '%' })];
    const c = measureChart(list, 'blood_pressure')!;
    expect(c.series.map((s) => s.name)).toEqual(['Top number', 'Bottom number']);
    expect(c.series[1].points.map((p) => p.v)).toEqual([80, 76]);
    expect(measureOptions(list).map((o) => o.id)).toEqual(['blood_pressure']);
  });
  it('shows nothing for a single reading or words that are not a number', () => {
    expect(measureChart([e({ metric: 'weight', value: '72', unit: 'kg' })], 'weight')).toBeNull();
    expect(measureChart([e({ metric: 'weight', value: 'heavy', unit: 'kg' }), e({ metric: 'weight', value: 'light', unit: 'kg' })], 'weight')).toBeNull();
  });
  it('adds water by day in one unit and leaves other units out', () => {
    const now = +new Date('2026-12-10T12:00:00');
    const list = [
      e({ kind: 'water', value: '250', unit: 'ml', at: '2026-12-08T09:00:00' }),
      e({ kind: 'water', value: '300', unit: 'ml', at: '2026-12-08T15:00:00' }),
      e({ kind: 'water', value: '8', unit: 'oz', at: '2026-12-09T09:00:00' }),
      e({ kind: 'water', value: '500', unit: 'ml', at: '2026-12-10T09:00:00' }),
    ];
    const c = waterChart(list, now)!;
    expect(c.unit).toBe('ml');
    expect(c.series[0].points.map((p) => p.shown)).toEqual(['550', '500']);
  });
  it('counts night sleep by the day it ended and leaves naps out', () => {
    const now = +new Date('2026-12-10T12:00:00');
    const list = [
      e({ kind: 'sleep', startedAt: '2026-12-08T22:00:00', at: '2026-12-09T06:00:00' }),
      e({ kind: 'sleep', startedAt: '2026-12-09T22:30:00', at: '2026-12-10T06:00:00' }),
      e({ kind: 'sleep', startedAt: '2026-12-10T13:00:00', at: '2026-12-10T14:00:00', nap: true }),
    ];
    const c = sleepChart(list, now)!;
    expect(c.series[0].points.map((p) => p.shown)).toEqual(['8 hours', '7 h 30 min']);
  });
});
