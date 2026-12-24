<script lang="ts">
  // A sticky note on Home. It is either the text someone set on their own Home, or one Board
  // note shown live (no second copy): it follows edits, and loses access when the board does.
  import { onMount, untrack } from 'svelte';
  import type { Api, BoardNotice } from '../../api/client';
  import { splitNotice } from '../note';
  import TileHead from './TileHead.svelte';

  let { api, groupId, text, notice = '', empty, denied, refresh = 0, title = 'Note' }: { title?: string; api: Api; groupId: string; text: string; notice?: string; empty: string; denied: string; refresh?: number } = $props();

  let live = $state<BoardNotice | null>(null);
  let phase = $state<'loading' | 'ok' | 'gone'>("loading");

  async function load() {
    const ref = splitNotice(notice);
    if (!ref) return;
    try {
      const r = await api.boardNotices(groupId, ref.boardId);
      live = r.notices.find((n) => n.id === ref.noticeId) ?? null;
      phase = live ? 'ok' : 'gone';
    } catch {
      live = null;
      phase = 'gone'; // access lost or the board is gone: the note is hidden, not shown stale
    }
  }
  onMount(() => void load());
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });
</script>

<TileHead id="note" {title} />
{#if notice}
  <a class="note" href="#/board" aria-label="Open the Bulletin Board">
    {#if phase === 'loading'}
      <span class="quiet">Loading</span>
    {:else if live}
      {#if live.title}<strong>{live.title}</strong>{/if}
      <span class="body">{live.text}</span>
    {:else}
      <span class="quiet">{denied}</span>
    {/if}
  </a>
{:else if text.trim()}
  <p class="note">{text}</p>
{:else}
  <p class="quiet">{empty}</p>
{/if}

<style>
  .note { display: grid; gap: var(--s1); margin: 0; color: inherit; text-decoration: none; white-space: pre-wrap; overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
