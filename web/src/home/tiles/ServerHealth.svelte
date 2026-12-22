<script lang="ts">
  // One line on how the server is doing, for Server Admins. The sentences are
  // on the This server card, behind Server Admin Mode.
  import { onMount } from 'svelte';
  import { Api, ApiError, type ServerHealth } from '../../api/client';
  import { ago } from '../../server/format';

  let { api, w, h, empty, denied }: { api: Api; w: number; h: number; empty: string; denied: string } = $props();
  let health = $state<ServerHealth | null>(null);
  let failed = $state(false);
  let refused = $state(false);

  onMount(async () => {
    try {
      health = await api.serverHealth();
    } catch (err) {
      if (err instanceof ApiError && err.status === 403) refused = true;
      else failed = true;
    }
  });
</script>

<div class="tile-server">
  {#if refused}
    <p class="quiet">{denied}</p>
  {:else if failed}
    <p class="quiet">{empty}</p>
  {:else if !health}
    <p class="quiet">Loading</p>
  {:else}
    <div class={['line', health.state === 'attention' && 'attention']}>
      {health.state === 'ok' ? 'The server is fine' : health.problemCount === 1 ? '1 thing needs attention' : `${health.problemCount} things need attention`}
    </div>
    {#if w >= 2 && h >= 2}
      <div class="quiet">{health.newestBackupAt ? `Newest backup ${ago(health.newestBackupAt)}` : 'No backup yet'}</div>
    {/if}
  {/if}
</div>

<style>
  .tile-server {
    display: grid;
    align-content: center;
    height: 100%;
    gap: var(--s1);
  }
  .line {
    font-family: 'Liberation Serif', Georgia, serif;
    font-weight: 700;
    font-size: var(--font-card);
  }
  .attention {
    color: var(--c-danger);
  }
  .quiet {
    margin: 0;
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
