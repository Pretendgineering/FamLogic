import { describe, expect, it } from 'vitest';
import { dueText, sortDue, type DueRow } from './maintenanceDue';

const row = (o: Partial<DueRow>): DueRow => ({ assetId: 'a', assetName: 'Boiler', ruleId: 'r', title: 'Service', overdue: false, soon: false, unit: '', group: 'Cedar', groupId: 'g', ...o });

describe('maintenance due tile', () => {
  it('puts overdue before soon before the rest, then by date', () => {
    const rows = [row({ title: 'later', dueOn: '2027-03-01' }), row({ title: 'soon', soon: true, dueOn: '2027-01-05' }), row({ title: 'late', overdue: true, dueOn: '2026-12-01' }), row({ title: 'sooner', dueOn: '2027-02-01' })];
    expect(sortDue(rows).map((r) => r.title)).toEqual(['late', 'soon', 'sooner', 'later']);
  });
  it('says when and how much', () => {
    expect(dueText(row({ dueOn: '2027-01-05' }), 'en-GB')).toMatch(/^due Tue,? 5 Jan,? 2027$/);
    expect(dueText(row({ overdue: true, dueOn: '2026-12-01' }), 'en-GB')).toMatch(/^overdue, was due Tue,? 1 Dec(,? 2026)?$/);
    expect(dueText(row({ remaining: 480, unit: 'km' }))).toBe('480 km left');
    expect(dueText(row({ remaining: -120.4, unit: 'km', overdue: true }))).toBe('overdue by 120 km');
  });
});
