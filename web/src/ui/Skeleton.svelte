<script lang="ts">
  // A stable placeholder in the shape of the content, never zeros from stale data.
  let { lines = 3 }: { lines?: number } = $props();
</script>

<div role="status" aria-label="Loading">
  {#each Array(lines) as _, i (i)}<div class="bar" style:width="{100 - i * 15}%"></div>{/each}
</div>

<style>
  .bar {
    height: 1em;
    margin: var(--s2) 0;
    border-radius: var(--r-badge);
    background: var(--c-surface-2);
    border: 1px solid var(--c-line);
  }
</style>
