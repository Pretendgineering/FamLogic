import type { Api } from '../api/client';

export interface Change {
  seq: number;
  kind: string;
  recordId: string;
  at: string;
}

const key = (group: string) => `famlogic.cursor.${group}`;

/**
 * Follows a group's change feed. It remembers where it got to on this device,
 * asks from there, and keeps asking until a page comes back empty.
 */
export class Feed {
  constructor(
    private readonly api: Pick<Api, 'groupChanges'>,
    private readonly store: { getItem(k: string): string | null; setItem(k: string, v: string): void },
    private readonly onChanges: (group: string, changes: Change[]) => void,
  ) {}

  cursor(group: string): number {
    const n = Number(this.store.getItem(key(group)));
    return Number.isFinite(n) && n > 0 ? n : 0;
  }

  async catchUp(group: string): Promise<number> {
    let seen = 0;
    for (let i = 0; i < 50; i++) {
      const after = this.cursor(group);
      const page = await this.api.groupChanges(group, after);
      if (page.changes.length) {
        this.onChanges(group, page.changes);
        seen += page.changes.length;
      }
      if (page.next <= after) break;
      this.store.setItem(key(group), String(page.next));
      if (page.changes.length === 0) break;
    }
    return seen;
  }
}
