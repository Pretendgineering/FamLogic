import { describe, expect, it } from 'vitest';
import { canDeleteForEveryoneNow, canEditNow, conversationName, deleteForEveryoneWarning, sealedStatement, sentAt, supervisedLine, unreadLabel } from './words';

describe('chat words', () => {
  it('names a conversation by who else is in it', () => {
    const ps = [{ membershipId: 'm1', name: 'Pat' }, { membershipId: 'm2', name: 'Sam' }];
    expect(conversationName({ kind: 'direct', title: '', participants: ps }, 'm1')).toBe('Sam');
    expect(conversationName({ kind: 'multi', title: 'Trip', participants: ps }, 'm1')).toBe('Trip');
    expect(conversationName({ kind: 'channel', title: '', participants: ps }, 'm1')).toBe('Everyone');
  });
  it('says plainly that supervision is on and by whom, and when it is read-only', () => {
    expect(supervisedLine({ supervised: false, supervisedBy: [], viaSupervision: false })).toBe('');
    expect(supervisedLine({ supervised: true, supervisedBy: ['Jules'], viaSupervision: false })).toContain('Jules can read messages and polls sent while it is on');
    expect(supervisedLine({ supervised: true, supervisedBy: ['Jules'], viaSupervision: true })).toContain('cannot write');
  });
  it('does not claim end-to-end encryption', () => {
    expect(sealedStatement).toContain('not end-to-end encrypted');
    expect(sealedStatement).toContain('can read private conversations');
    expect(sealedStatement).not.toContain('audit');
    expect(sentAt('2026-12-23T10:05:00.000Z')).toBe('2026-12-23 10:05 UTC');
  });
});

describe('editing and deleting words', () => {
  const sent = '2026-12-23T10:00:00Z';
  const at = (min: number) => Date.parse(sent) + min * 60000;
  const mine = { mine: true, kind: 'message', sentAt: sent };
  it('offers edit for thirty minutes and delete for everyone for a day, to the sender only', () => {
    expect(canEditNow(mine, at(30))).toBe(true);
    expect(canEditNow(mine, at(31))).toBe(false);
    expect(canDeleteForEveryoneNow(mine, at(24 * 60))).toBe(true);
    expect(canDeleteForEveryoneNow(mine, at(24 * 60 + 1))).toBe(false);
    expect(canEditNow({ ...mine, mine: false }, at(1))).toBe(false);
    expect(canEditNow({ ...mine, deleted: true }, at(1))).toBe(false);
    expect(canDeleteForEveryoneNow({ ...mine, kind: 'system' }, at(1))).toBe(false);
  });
  it('says how long deleted text is kept and who can read it meanwhile', () => {
    expect(deleteForEveryoneWarning).toContain('30 days');
    expect(deleteForEveryoneWarning).toContain('Nobody can read it');
  });
  it('shows unread counts only when there are some', () => {
    expect(unreadLabel(0)).toBe('');
    expect(unreadLabel(3)).toBe(' (3 unread)');
  });
});

describe('report words', () => {
  it('names the reviewers, or says plainly that nobody has been chosen', async () => {
    const { reportExplainer, reportStateLine, noReviewerLine } = await import('./words');
    expect(reportExplainer(['Pat'])).toContain('Pat is chosen to review reports');
    expect(reportExplainer(['Pat', 'Jules'])).toContain('Pat and Jules are chosen');
    expect(reportExplainer([])).toContain('Nobody in this group has been chosen to review reports yet');
    expect(reportExplainer([])).toContain('kept while the report is open');
    expect(noReviewerLine(['Sam'])).toContain('Talk to Sam, who is a Group Admin here');
    expect(noReviewerLine([])).toContain('an adult you trust in person');
    expect(reportStateLine('open')).toBe('Waiting for review');
    expect(reportStateLine('removed')).toBe('Message removed for everyone');
    expect(reportStateLine('dismissed')).toBe('Dismissed');
  });
});

import { attachmentExplainer, sizeLabel } from './words';
describe('attachments words', () => {
  it('says pictures are cleaned and sizes are short', () => {
    expect(attachmentExplainer).toContain('cleaned of their location');
    expect(sizeLabel(500)).toBe('500 B');
    expect(sizeLabel(2048)).toBe('2 KB');
    expect(sizeLabel(3 * 1024 * 1024)).toBe('3.0 MB');
  });
});

import { isoToLocal, scheduledStateLine, whenToIso } from './words';
describe('scheduled words', () => {
  it('turns a local time into an ISO time and back, and rejects nonsense', () => {
    const iso = whenToIso('2026-12-24T09:30');
    expect(iso).toMatch(/^2026-12-24T|^2026-12-23T/);
    expect(isoToLocal(iso)).toBe('2026-12-24T09:30');
    expect(whenToIso('')).toBe('');
    expect(scheduledStateLine('held')).toContain('look at it');
  });
});

import { clock, isVoice, repeatLabel, windowLabel } from './words';
describe('window words', () => {
  it('reads minutes as words and honours a group window', () => {
    expect(windowLabel(30)).toBe('30 minutes');
    expect(windowLabel(60)).toBe('1 hour');
    expect(windowLabel(120)).toBe('2 hours');
    expect(windowLabel(1440)).toBe('1 day');
    expect(windowLabel(1)).toBe('1 minute');
    const m = { mine: true, kind: 'message', sentAt: new Date(Date.now() - 10 * 60000).toISOString() };
    expect(canEditNow(m, Date.now())).toBe(true);
    expect(canEditNow(m, Date.now(), 5 * 60000)).toBe(false);
  });
});

describe('repeating scheduled messages', () => {
  it('names each repeat in words', () => {
    expect(repeatLabel('')).toBe('Send once');
    expect(repeatLabel(undefined)).toBe('Send once');
    expect(repeatLabel('weekly')).toBe('Every week');
    expect(repeatLabel('monthly')).toBe('Every month');
  });
});

describe('voice messages', () => {
  it('shows a recording time and tells voice from other files', () => {
    expect(clock(0)).toBe('0:00');
    expect(clock(65)).toBe('1:05');
    expect(clock(300)).toBe('5:00');
    expect(isVoice('audio/webm')).toBe(true);
    expect(isVoice('image/png')).toBe(false);
  });
});
