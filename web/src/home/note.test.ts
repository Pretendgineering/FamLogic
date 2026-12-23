import { describe, expect, it } from 'vitest';
import { joinNotice, splitNotice } from './note';

describe('note tile reference', () => {
  it('round trips a board note', () => {
    expect(splitNotice(joinNotice('b1', 'n9'))).toEqual({ boardId: 'b1', noticeId: 'n9' });
  });
  it('reads nothing from an empty or broken value', () => {
    for (const v of [undefined, '', 'b1', '/n9', 'b1/']) expect(splitNotice(v)).toBeNull();
  });
});
