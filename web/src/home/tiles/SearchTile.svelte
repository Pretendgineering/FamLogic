<script lang="ts">
  // A search box on Home. It opens Universal Search with what was typed; with room, it also lists
  // the person's latest searches. It holds nothing of its own, so there is nothing to lose access to.
  import { onMount } from 'svelte';
  import type { Api } from '../../api/client';
  import { searchHash } from '../../search/plan';

  let { api, h, empty }: { api: Api; h: number; empty: string } = $props();
  let text = $state('');
  let recent = $state<string[]>([]);

  onMount(() => {
    if (h >= 2) void api.recentSearches().then((r) => (recent = r.searches.map((s) => s.text).filter(Boolean).slice(0, 3))).catch(() => (recent = []));
  });
  function go(q: string) {
    location.hash = searchHash(q);
  }
</script>

<form class="s" onsubmit={(e) => { e.preventDefault(); go(text); }}>
  <label class="sr" for="home-search">Search</label>
  <input id="home-search" type="search" bind:value={text} placeholder="Search" title={empty} autocomplete="off" />
  {#if recent.length > 0}
    <ul>
      {#each recent as r (r)}<li><button type="button" class="link" onclick={() => go(r)}>{r}</button></li>{/each}
    </ul>
  {/if}
</form>

<style>
  .s { min-width: 0; display: grid; align-content: start; gap: var(--s2); }
  input { box-sizing: border-box; width: 100%; min-width: 0; min-height: var(--control-min); border: 1px solid var(--c-line); border-radius: var(--r-field); padding: 0 var(--s3); background: var(--c-surface); color: var(--c-text); font: inherit; }
  ul { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s1); }
  .link { background: none; border: 0; padding: 0; color: var(--c-text); text-decoration: underline; font: inherit; cursor: pointer; text-align: left; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
