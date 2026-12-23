<script lang="ts">
  // Changes made without a connection that the server did not accept, each with
  // its reason, until the person has seen it. Same words as the Android app.
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import { describeChange } from '../lib/offlineChanges';
  import type { Command } from '../lib/outbox';

  let { rows, ondismiss }: { rows: (Command & { key: string })[]; ondismiss: (key: string) => void } = $props();
</script>

{#each rows as r (r.key)}
  <div class="row">
    <Banner kind="error">{describeChange(r.kind)} was not accepted. {r.reason ?? ''}</Banner>
    <Button variant="secondary" onclick={() => ondismiss(r.key)}>Dismiss</Button>
  </div>
{/each}

<style>
  .row {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--s2);
    margin-bottom: var(--s3);
  }
</style>
