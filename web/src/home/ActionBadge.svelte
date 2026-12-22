<script lang="ts">
  // A mark for what needs this person. It has a symbol and words, so it never
  // relies on colour. Nothing is drawn for zero.
  let { count, what }: { count: number; what: string } = $props();
</script>

{#if count > 0}
  <span class="action" role="status"><span class="mark" aria-hidden="true">!</span> {count} {what}</span>
{/if}

<style>
  .action { display: inline-flex; align-items: center; gap: var(--s1); justify-self: start; padding: 0 var(--s2); border: 2px solid var(--c-danger); border-radius: var(--r-badge); font-size: var(--font-hint); font-weight: 700; color: inherit; }
  .mark { display: inline-grid; place-items: center; inline-size: 1.1em; block-size: 1.1em; border-radius: 50%; background: var(--c-danger); color: var(--c-surface); font-size: 0.85em; }
</style>
