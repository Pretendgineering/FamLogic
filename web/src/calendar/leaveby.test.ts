import { describe, expect, it } from 'vitest';
import { leaveText, readForm } from './leaveby';

describe('leave-by form', () => {
  it('says the setting in one line', () => {
    expect(leaveText({})).toBe('');
    expect(leaveText({ travelMinutes: 20, prepMinutes: 10, bufferMinutes: 5 })).toBe('20 min to get there, 10 min to get ready, 5 min to spare.');
    expect(leaveText({ travelMinutes: 20, prepMinutes: 0, bufferMinutes: 0 })).toBe('20 min to get there.');
  });
  it('needs travel minutes or a saved trip', () => {
    expect(readForm('', '', '', '').ok).toBe(false);
    expect(readForm('0', '', '', '').ok).toBe(false);
    expect(readForm('721', '', '', '').ok).toBe(false);
    expect(readForm('12.5', '', '', '').ok).toBe(false);
    expect(readForm('', '', '', 'trip1')).toEqual({ ok: true, body: { savedTripId: 'trip1', prepMinutes: undefined, bufferMinutes: undefined } });
  });
  it('checks the buffers and leaves empty ones to the default', () => {
    expect(readForm('20', '300', '', '').ok).toBe(false);
    expect(readForm('20', '', '130', '').ok).toBe(false);
    expect(readForm('20', '', '', '')).toEqual({ ok: true, body: { travelMinutes: 20, prepMinutes: undefined, bufferMinutes: undefined } });
    expect(readForm('20', '0', '0', '')).toEqual({ ok: true, body: { travelMinutes: 20, prepMinutes: 0, bufferMinutes: 0 } });
  });
});
