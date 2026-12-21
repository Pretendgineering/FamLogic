<script lang="ts">
  import type { Snippet } from 'svelte';
  // Says what belongs here. The Add action is passed in only when permitted.
  let { what, add }: { what: string; add?: Snippet } = $props();
</script>

<div class="empty">
  <p>{what}</p>
  {#if add}{@render add()}{/if}
</div>

<style>
  .empty {
    text-align: center;
    padding: var(--s5);
    color: var(--c-muted);
  }
</style>
