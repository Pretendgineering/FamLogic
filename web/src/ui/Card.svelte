<script lang="ts">
  import type { Snippet } from 'svelte';
  let { title, children }: { title?: string; children: Snippet } = $props();
</script>

<section class="card">
  {#if title}<h2>{title}</h2>{/if}
  {@render children()}
</section>

<style>
  .card {
    background: var(--c-surface);
    border: 1px solid var(--c-line);
    border-radius: var(--r-card);
    padding: var(--s5);
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.08);
  }
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--font-card);
  }
</style>
