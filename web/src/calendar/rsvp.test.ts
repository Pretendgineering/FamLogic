import { describe, expect, it } from 'vitest';
import type { CalendarInvite } from '../api/client';
import { answerFor, responseLabel, summary } from './rsvp';

const inv = (member: string, response: CalendarInvite['response'], guests = 0, dates: CalendarInvite['dates'] = {}): CalendarInvite => ({ member, required: false, response, guests, dates });

describe('rsvp', () => {
  it('names each answer in plain words', () => {
    expect(responseLabel('awaiting')).toBe('Awaiting response');
    expect(responseLabel('not_attending')).toBe('Not attending');
  });
  it('lets one date have its own answer and otherwise follows the whole event', () => {
    const i = inv('a', 'attending', 1, { '2027-01-04T19:00:00': { response: 'not_attending', guests: 0 } });
    expect(answerFor(i, '2027-01-04T19:00:00')).toEqual({ response: 'not_attending', guests: 0 });
    expect(answerFor(i, '2027-01-11T19:00:00')).toEqual({ response: 'attending', guests: 1 });
    expect(answerFor(i, null)).toEqual({ response: 'attending', guests: 1 });
  });
  it('summarises with guests counted', () => {
    expect(summary([inv('a', 'attending', 2), inv('b', 'attending'), inv('c', 'maybe'), inv('d', 'awaiting'), inv('e', 'not_attending')])).toBe(
      '2 attending (4 with guests), 1 maybe, 1 not attending, 1 awaiting',
    );
    expect(summary([])).toBe('');
  });
});
