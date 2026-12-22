<script lang="ts">
  // The page a Care Card link opens. No sign-in. A card that is unknown, expired or
  // stopped all look the same, so nothing is learned about the family.
  import { onMount } from 'svelte';
  import { Api, ApiError, type CareCardView } from '../api/client';
  import CareCardBody from '../profiles/CareCardBody.svelte';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, secret }: { api: Api; secret: string } = $props();
  let view = $state<CareCardView | null>(null);
  let gone = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      view = await api.openCareCard(secret);
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.status === 400)) gone = true;
      else error = e instanceof Error ? e.message : 'Cannot reach the server. Check the connection and try again.';
    }
  });
</script>

{#if gone}
  <Card title="This care card is not available">
    <p>It may have expired or been stopped. Ask the person who sent it for a new one.</p>
  </Card>
{:else if error}
  <Card title="Cannot open this card"><Banner kind="error">{error}</Banner></Card>
{:else if view}
  <Card><CareCardBody {view} /></Card>
  {#if view.allowPrint}
    <Button variant="secondary" onclick={() => window.print()}>Print</Button>
    <p class="warn">A printed copy cannot be taken back if the card is stopped later.</p>
  {/if}
{:else}
  <Skeleton lines={4} />
{/if}

<style>
  .warn { color: var(--c-muted); font-size: var(--font-hint); }
</style>
