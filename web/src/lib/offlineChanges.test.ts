import { describe, expect, it } from 'vitest';
import { ApiError, type Api, type Task } from '../api/client';
import { CHANGED_FIRST, commandToTaskChange, describeChange, lostConnection, OfflineChanges, overlayTasks, sendQueued, waitingChoreIds } from './offlineChanges';
import { memoryStorage, Outbox } from './outbox';

const task = (over: Partial<Task>): Task => ({ id: 't1', status: 'open', revision: 3, items: [{ id: 'i1', text: 'Milk', done: false }], ...over }) as Task;

function fake(calls: string[], fail?: Error): Api {
  const rec = (n: string) => async (...a: unknown[]) => {
    calls.push(`${n}:${a.join(',')}`);
    if (fail) throw fail;
    return {};
  };
  return { completeTask: rec('complete'), reopenTask: rec('reopen'), setTaskItem: rec('item'), completeChore: rec('chore') } as unknown as Api;
}

const queue = () => {
  let n = 0;
  return new OfflineChanges(async () => new Outbox(memoryStorage(), () => `req-${++n}`));
};

describe('offline task and chore changes', () => {
  it('keeps a tick, shows it on the list, and sends it once with the same id', async () => {
    const q = queue();
    expect(await q.add({ kind: 'task.complete', groupId: 'g1', recordId: 't1', expectedRevision: 3, payload: { done: true } })).toBe(true);
    const waiting = (await q.waiting('g1')).map(commandToTaskChange);
    expect(overlayTasks([task({})], waiting.filter((w) => w !== null))[0].status).toBe('done');
    expect(await q.waiting('g2')).toEqual([]);
    const calls: string[] = [];
    expect(await q.flush(fake(calls))).toEqual({ sent: 1, rejected: 0 });
    expect(calls).toEqual(['complete:g1,t1,3,req-1']);
    expect(await q.pendingCount()).toBe(0);
  });

  it('an untick and a checklist tick use the right calls', async () => {
    const q = queue();
    await q.add({ kind: 'task.complete', groupId: 'g1', recordId: 't1', expectedRevision: 3, payload: { done: false } });
    await q.add({ kind: 'task.item', groupId: 'g1', recordId: 't1', expectedRevision: 3, payload: { itemId: 'i1', done: true } });
    await q.add({ kind: 'chore.complete', groupId: 'g1', recordId: 'o1', payload: {} });
    const calls: string[] = [];
    await q.flush(fake(calls));
    expect(calls.map((c) => c.split(':')[0])).toEqual(['reopen', 'item', 'chore']);
  });

  it('a refusal stays, with the reason, until dismissed, and a lost connection keeps the change', async () => {
    const q = queue();
    await q.add({ kind: 'task.complete', groupId: 'g1', recordId: 't1', expectedRevision: 3, payload: { done: false } });
    expect(await q.flush(fake([], new ApiError('Cannot reach the server.', 0)))).toEqual({ sent: 0, rejected: 0 });
    expect(await q.pendingCount()).toBe(1);
    expect(await q.flush(fake([], new ApiError('someone changed this since your version', 409)))).toEqual({ sent: 0, rejected: 1 });
    const [r] = await q.rejected('g1');
    expect(r.reason).toContain(CHANGED_FIRST);
    expect(r.reason).toContain('someone changed this since your version');
    expect(await q.pendingCount()).toBe(0);
    await q.dismiss(r.key);
    expect(await q.rejected('g1')).toEqual([]);
  });

  it('keeps nothing where the browser cannot seal it', async () => {
    const q = new OfflineChanges(async () => {
      throw new Error('no secure crypto');
    });
    expect(await q.add({ kind: 'task.complete', groupId: 'g1', recordId: 't1', expectedRevision: 3, payload: { done: true } })).toBe(false);
  });

  it('small helpers', async () => {
    expect(lostConnection(new ApiError('x', 0))).toBe(true);
    expect(lostConnection(new ApiError('x', 409))).toBe(false);
    expect(describeChange('chore.complete')).toBe('Marking a chore done');
    expect(waitingChoreIds([{ kind: 'chore.complete', recordId: 'o1' } as never]).has('o1')).toBe(true);
    expect(await sendQueued(fake([]), { kind: 'task.item', groupId: 'g', requestId: 'r', payload: {}, createdAt: '', attempts: 0, state: 'pending' })).toMatchObject({ ok: false, retry: false });
  });
});
