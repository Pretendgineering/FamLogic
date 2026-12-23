import { describe, expect, it } from 'vitest';
import { draftFrom, eventBody, eventEnd, missing, taskBody, type Preview } from './plan';

const pv = (o: Partial<Preview>): Preview => ({ destination: 'task', title: 'Buy milk', ready: true, ...o });

describe('quick add plan', () => {
  it('needs nothing for a clear task', () => {
    const p = pv({});
    expect(missing(p, draftFrom(p))).toEqual([]);
  });
  it('asks for what the server could not settle', () => {
    const p = pv({ ready: false, questions: [{ field: 'person', message: 'Who?' }, { field: 'date', message: 'Which?' }] });
    const d = draftFrom(p);
    expect(missing(p, d)).toEqual(['a day', 'who it is for']);
    d.date = '2026-12-24';
    d.people = ['m1'];
    expect(missing(p, d)).toEqual([]);
  });
  it('an event is never saved without a day and a time', () => {
    const p = pv({ destination: 'event', date: '2026-12-25' });
    expect(missing(p, draftFrom(p))).toEqual(['a time']);
  });
  it('ends an event an hour later, across midnight too', () => {
    expect(eventEnd('2026-12-25', '15:30')).toBe('2026-12-25T16:30:00');
    expect(eventEnd('2026-12-31', '23:30')).toBe('2027-01-01T00:30:00');
  });
  it('builds the create bodies', () => {
    const d = { ...draftFrom(pv({ date: '2026-12-24', people: ['m1'], repeat: 'FREQ=DAILY' })) };
    const t = taskBody(d, 'c1');
    expect(t).toMatchObject({ title: 'Buy milk', assignees: ['m1'], repeat: { rule: 'FREQ=DAILY' }, changeId: 'c1' });
    expect(t.due).toMatch(/^2026-12-2[45]T/);
    expect(taskBody(draftFrom(pv({})), 'c2').due).toBeUndefined();
    const e = eventBody({ ...d, destination: 'event', time: '09:00' }, 'cal', 'UTC', 'c3');
    expect(e).toMatchObject({ calendarId: 'cal', start: '2026-12-24T09:00:00', end: '2026-12-24T10:00:00', zone: 'UTC', rule: 'FREQ=DAILY' });
  });
});
