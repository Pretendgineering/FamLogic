<script lang="ts">
  // A list beside its detail. On a wide screen both show, with a quiet line in the detail
  // pane until something is picked; on a phone one shows at a time and the detail takes over
  // when something is open. The screen supplies its own way back.
  import { tick, untrack, type Snippet } from 'svelte';

  let { showDetail, list, detail, empty = 'Pick one on the left.' }: {
    showDetail: boolean;
    list: Snippet;
    detail: Snippet;
    empty?: string;
  } = $props();

  let listEl = $state<HTMLElement>();
  let detailEl = $state<HTMLElement>();
  let was = untrack(() => showDetail);
  let opener: HTMLElement | null = null;
  // On a phone the other pane replaces this one, so keyboard and screen-reader focus follows:
  // into the detail when something opens, back to the row that was open when it closes.
  $effect(() => {
    const now = showDetail;
    if (now === was) return;
    was = now;
    if (!window.matchMedia('(max-width: 59.99rem)').matches) return;
    if (now && listEl?.contains(document.activeElement)) opener = document.activeElement as HTMLElement;
    void tick().then(() => {
      if (now) detailEl?.focus();
      else (opener?.isConnected ? opener : listEl?.querySelector<HTMLElement>('button, a, input'))?.focus();
    });
  });
</script>

<div class={["two", { open: showDetail }]}>
  <div class="pane list" bind:this={listEl}>{@render list()}</div>
  <div class="pane detail" tabindex="-1" bind:this={detailEl}>
    {#if showDetail}{@render detail()}{:else}<p class="none">{empty}</p>{/if}
  </div>
</div>

<style>
  .two { display: grid; gap: var(--s4); min-width: 0; }
  .pane { min-width: 0; }
  /* Narrow: one pane. */
  .two:not(.open) .detail { display: none; }
  .two.open .list { display: none; }
  .detail:focus { outline: none; }
  .none { margin: 0; color: var(--c-muted); }
  @media (min-width: 60rem) {
    .two { grid-template-columns: minmax(15rem, 1fr) 2fr; align-items: start; }
    .two:not(.open) .detail, .two.open .list { display: block; }
    .detail { padding-left: var(--s4); border-left: 1px solid var(--c-line); }
    .list :global(.back), .detail :global(.back) { display: none; }
  }
</style>
