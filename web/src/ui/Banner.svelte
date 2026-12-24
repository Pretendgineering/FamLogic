<script lang="ts">
  import type { Snippet } from 'svelte';
  // Each kind has its own icon shape, so the state never rests on colour alone.
  let { kind = 'info', children }: { kind?: 'info' | 'warn' | 'error' | 'success'; children: Snippet } = $props();
</script>

<div class="banner {kind}" role={kind === 'error' ? 'alert' : 'status'}>
  <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
    {#if kind === 'info'}<circle cx="12" cy="12" r="9" /><path d="M12 11v6m0-9v1" />
    {:else if kind === 'warn'}<path d="M12 3 2 21h20L12 3Zm0 6v5m0 3v1" />
    {:else if kind === 'error'}<path d="M8 3h8l5 5v8l-5 5H8l-5-5V8l5-5Zm1 6 6 6m0-6-6 6" />
    {:else}<circle cx="12" cy="12" r="9" /><path d="m8 12 3 3 5-6" />{/if}
  </svg>
  <div>{@render children()}</div>
</div>

<style>
  .banner {
    display: flex;
    gap: var(--s3);
    align-items: flex-start;
    padding: var(--s3) var(--s4);
    margin-bottom: var(--s3);
    border-radius: var(--r-field);
    background: var(--c-accent-soft);
    border: 2px solid transparent;
    color: var(--c-text);
  }
  .warn {
    border-color: var(--c-secondary);
  }
  .error {
    border-color: var(--c-danger);
  }
  .success {
    border-color: var(--c-accent);
  }
  .icon {
    flex: none;
    width: 1.5em;
    height: 1.5em;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
