<script lang="ts">
  import { getContext, type Snippet } from 'svelte';
  let { title, children }: { title?: string; children: Snippet } = $props();
  // The page header already says what the page is; a card that would repeat it
  // keeps its name for screen readers only.
  const page = getContext<{ title: string } | undefined>('pageTitle');
  const repeats = $derived(!!title && title === page?.title);
</script>

<!-- A soft raised card: a faint outline and a small shadow, never a flat box. -->
<section class="card">
  {#if title}<h2 class={repeats ? 'sr' : undefined}>{title}</h2>{/if}
  {@render children()}
</section>

<style>
  .card {
    background: var(--c-surface);
    border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent);
    border-radius: var(--r-card);
    padding: var(--s5);
    box-shadow: var(--shadow);
  }
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--font-card);
  }
</style>
