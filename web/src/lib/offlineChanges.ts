// Changes to tasks and chores made without a connection (spec 04D, 12.7). The
// Outbox keeps each one, sealed on this device, with the id the server uses to
// apply it once. This file says which changes may wait, how they are sent,
// what a waiting change looks like on screen, and how a refusal is worded. The
// kinds and the wording match the Android app, so both behave the same.

import { ApiError, type Api } from '../api/client';
import type { Task } from '../api/client';
import { browserStorage, Outbox, sealedStorage, type Command, type SendResult } from './outbox';

export const KIND_TASK_COMPLETE = 'task.complete';
export const KIND_TASK_ITEM = 'task.item';
export const KIND_CHORE_COMPLETE = 'chore.complete';

/** The line shown when the server refused a waiting change because someone else got there first. */
export const CHANGED_FIRST = 'Someone changed this first. Open it and make the change again.';

export type TaskChange =
  | { type: 'complete'; taskId: string; revision: number; done: boolean }
  | { type: 'item'; taskId: string; revision: number; itemId: string; done: boolean };

/** What a waiting change was, in words, for the review list. */
export function describeChange(kind: string): string {
  switch (kind) {
    case KIND_TASK_COMPLETE:
      return 'Ticking a task';
    case KIND_TASK_ITEM:
      return 'Ticking a checklist item';
    case KIND_CHORE_COMPLETE:
      return 'Marking a chore done';
    default:
      return 'A change';
  }
}

/** True when the server could not be reached at all, as opposed to answering no. */
export function lostConnection(e: unknown): boolean {
  return e instanceof ApiError && e.status === 0;
}

/** How one waiting change is sent. A lost connection or sign-in keeps it; a refusal gives the reason. */
export async function sendQueued(api: Api, c: Command): Promise<SendResult> {
  try {
    if (c.kind === KIND_TASK_COMPLETE) {
      const done = c.payload.done === true;
      if (!c.recordId || c.expectedRevision === undefined) return { ok: false, retry: false, reason: 'This change could not be read on this device.' };
      if (done) await api.completeTask(c.groupId, c.recordId, c.expectedRevision, c.requestId);
      else await api.reopenTask(c.groupId, c.recordId, c.expectedRevision, c.requestId);
    } else if (c.kind === KIND_TASK_ITEM) {
      const itemId = c.payload.itemId;
      if (!c.recordId || c.expectedRevision === undefined || typeof itemId !== 'string') return { ok: false, retry: false, reason: 'This change could not be read on this device.' };
      await api.setTaskItem(c.groupId, c.recordId, itemId, c.expectedRevision, c.requestId, c.payload.done === true);
    } else if (c.kind === KIND_CHORE_COMPLETE) {
      if (!c.recordId) return { ok: false, retry: false, reason: 'This change could not be read on this device.' };
      await api.completeChore(c.groupId, c.recordId, c.requestId, typeof c.payload.note === 'string' ? c.payload.note : undefined);
    } else {
      return { ok: false, retry: false, reason: 'This change could not be read on this device.' };
    }
    return { ok: true };
  } catch (e) {
    if (e instanceof ApiError) {
      if (e.status === 0 || e.status === 401) return { ok: false, retry: true };
      if (e.status === 409) return { ok: false, retry: false, reason: `${CHANGED_FIRST} (${e.message})` };
      return { ok: false, retry: false, reason: e.message || 'The server did not accept this change.' };
    }
    return { ok: false, retry: true };
  }
}

/** Shows what still waits on top of the list the server sent, so the screen matches what the person did. */
export function overlayTasks(tasks: Task[], waiting: TaskChange[]): Task[] {
  let out = tasks;
  for (const w of waiting) {
    if (w.type === 'complete') out = out.map((t) => (t.id === w.taskId ? { ...t, status: w.done ? 'done' : 'open' } : t));
    else out = out.map((t) => (t.id === w.taskId ? { ...t, items: t.items.map((i) => (i.id === w.itemId ? { ...i, done: w.done } : i)) } : t));
  }
  return out;
}

export function commandToTaskChange(c: Command): TaskChange | null {
  if (c.kind === KIND_TASK_COMPLETE && c.recordId && c.expectedRevision !== undefined) {
    return { type: 'complete', taskId: c.recordId, revision: c.expectedRevision, done: c.payload.done === true };
  }
  if (c.kind === KIND_TASK_ITEM && c.recordId && c.expectedRevision !== undefined && typeof c.payload.itemId === 'string') {
    return { type: 'item', taskId: c.recordId, revision: c.expectedRevision, itemId: c.payload.itemId, done: c.payload.done === true };
  }
  return null;
}

/** Ids of chore occurrences with a completion waiting to be sent. */
export function waitingChoreIds(waiting: Command[]): Set<string> {
  return new Set(waiting.filter((c) => c.kind === KIND_CHORE_COMPLETE && c.recordId).map((c) => c.recordId as string));
}

type Listener = () => void;

/**
 * The queue the screens share. It opens the sealed outbox on first use; where
 * the browser cannot seal changes (a page without secure crypto, such as plain
 * http on the home network) nothing is queued, and the person is told so
 * instead of changes being kept unprotected.
 */
export class OfflineChanges {
  private box: Outbox | null = null;
  private tried = false;
  private listeners = new Set<Listener>();
  private flushing = false;

  constructor(private readonly open: () => Promise<Outbox> = defaultOpen) {}

  private async outbox(): Promise<Outbox | null> {
    if (this.box) return this.box;
    if (this.tried) return null;
    this.tried = true;
    try {
      this.box = await this.open();
    } catch {
      this.box = null;
    }
    return this.box;
  }

  subscribe(f: Listener): () => void {
    this.listeners.add(f);
    return () => this.listeners.delete(f);
  }
  private changed() {
    for (const f of this.listeners) f();
  }

  /** Keep a change for sending later. Returns false when this browser cannot keep it safely. */
  async add(c: { kind: string; groupId: string; recordId?: string; expectedRevision?: number; payload: Record<string, unknown> }): Promise<boolean> {
    const box = await this.outbox();
    if (!box) return false;
    await box.enqueue(c);
    this.changed();
    return true;
  }

  async waiting(groupId: string): Promise<Command[]> {
    const box = await this.outbox();
    if (!box) return [];
    return (await box.list()).filter((c) => c.groupId === groupId && c.state === 'pending');
  }

  async rejected(groupId: string): Promise<(Command & { key: string })[]> {
    const box = await this.outbox();
    if (!box) return [];
    return (await box.list()).filter((c) => c.groupId === groupId && c.state === 'rejected');
  }

  async pendingCount(): Promise<number> {
    const box = await this.outbox();
    return box ? box.pendingCount() : 0;
  }

  async dismiss(key: string): Promise<void> {
    const box = await this.outbox();
    if (box) await box.dismiss(key);
    this.changed();
  }

  /** Send what waits, oldest first, once at a time. Returns how many were sent or refused. */
  async flush(api: Api): Promise<{ sent: number; rejected: number }> {
    const box = await this.outbox();
    if (!box || this.flushing) return { sent: 0, rejected: 0 };
    this.flushing = true;
    try {
      const r = await box.flush((c) => sendQueued(api, c));
      if (r.sent || r.rejected) this.changed();
      return { sent: r.sent, rejected: r.rejected };
    } finally {
      this.flushing = false;
    }
  }
}

async function defaultOpen(): Promise<Outbox> {
  const { storage, key } = await browserStorage('famlogic-outbox');
  return new Outbox(sealedStorage(storage, key));
}

/** The one queue the whole web app shares. */
export const offlineChanges = new OfflineChanges();
