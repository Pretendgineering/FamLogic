import { describe, expect, it } from 'vitest';
import { itemsText, offerMatches } from './offers';

describe('checklist offers for an event', () => {
  it('asks by series, calendar and category', () => {
    expect(offerMatches({ uid: 'u1@famlogic', calendarId: 'c1', category: ' Camping ' })).toEqual([
      { kind: 'event_series', value: 'u1@famlogic' },
      { kind: 'event_calendar', value: 'c1' },
      { kind: 'event_category', value: 'Camping' },
    ]);
  });
  it('leaves out what the event does not have', () => {
    expect(offerMatches({ uid: '', calendarId: 'c1' })).toEqual([{ kind: 'event_calendar', value: 'c1' }]);
    expect(offerMatches({ uid: '', calendarId: 'c1', category: '  ' }).length).toBe(1);
  });
  it('counts in plain words', () => {
    expect(itemsText(1)).toBe('1 thing');
    expect(itemsText(4)).toBe('4 things');
  });
});
