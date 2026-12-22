<script lang="ts">
  // A note someone wrote on their own Home: the text they set, wrapped to the tile.
  let { text, empty }: { text: string; empty: string } = $props();
</script>

{#if text.trim()}
  <p class="note">{text}</p>
{:else}
  <p class="quiet">{empty}</p>
{/if}

<style>
  .note { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
