<script lang="ts">
  // The outside services the map can use. Both start off. Each line says plainly what it tells
  // the outside service, so the person switching it on knows.
  import { onMount } from 'svelte';
  import { Api, ApiError, type MapServices } from '../api/client';
  import Banner from '../ui/Banner.svelte';

  let { api }: { api: Api } = $props();
  let cfg = $state<MapServices | null>(null);
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    try {
      cfg = await api.adminMapServices();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load map services.';
    }
  });
  async function set(body: { tiles?: boolean; search?: boolean }) {
    busy = true;
    error = '';
    try {
      cfg = await api.setMapServices(body);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change that.';
    } finally {
      busy = false;
    }
  }
</script>

<section aria-label="Map services">
  <h3>Map services</h3>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if cfg}
    <label class="check">
      <input type="checkbox" checked={cfg.tiles} disabled={busy} onchange={(e) => void set({ tiles: (e.currentTarget as HTMLInputElement).checked })} />
      Show map pictures
    </label>
    <p class="quiet">Each person's browser loads the pictures from {cfg.tileUrl}. That server learns the device's address and roughly the area being looked at. The public OpenStreetMap servers are for light use; a larger family should run its own and set FAMLOGIC_TILE_URL.</p>
    <label class="check">
      <input type="checkbox" checked={cfg.search} disabled={busy} onchange={(e) => void set({ search: (e.currentTarget as HTMLInputElement).checked })} />
      Search for addresses
    </label>
    <p class="quiet">This server asks the search service on a person's behalf, at most once a second. Only the words typed are sent, never a name, account or position. Set FAMLOGIC_SEARCH_URL to use your own; a server on your home network also has to be on the list of allowed addresses above.</p>
  {/if}
</section>

<style>
  section { display: grid; gap: var(--s2); min-width: 0; }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; overflow-wrap: anywhere; }
</style>
