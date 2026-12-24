<script lang="ts">
  // The Android apps this server carries, and whether it offers them to people's phones.
  // A server built from source carries none.
  import { onMount } from 'svelte';
  import { Api, ApiError, type AppUpdatesAdmin } from '../api/client';
  import Banner from '../ui/Banner.svelte';

  let { api }: { api: Api } = $props();
  let cfg = $state<AppUpdatesAdmin | null>(null);
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    try {
      cfg = await api.adminAppUpdates();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the app files.';
    }
  });
  async function set(serving: boolean) {
    busy = true;
    error = '';
    try {
      cfg = await api.setAppUpdatesServing(serving);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change that.';
    } finally {
      busy = false;
    }
  }
  const mb = (n: number) => `${Math.max(1, Math.round(n / 1048576))} MB`;
</script>

<section aria-label="Apps from this server">
  <h3>Apps from this server</h3>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if cfg}
    {#if cfg.hasFiles}
      <label class="check">
        <input type="checkbox" checked={cfg.serving} disabled={busy} onchange={(e) => void set((e.currentTarget as HTMLInputElement).checked)} />
        Offer these apps to people's phones
      </label>
      <p class="quiet">Version {cfg.release}. A phone is only ever offered the build for the app it already has, and the app checks the file against this server's record and its own signature before installing. Nothing is installed without the person's own go-ahead.</p>
      <ul>
        {#each cfg.builds as b (b.package)}
          <li>{b.product === 'launcher' ? 'Launcher' : 'App'}, {b.edition === 'foss' ? 'FOSS' : 'Google'} edition <span class="quiet">{b.versionName}, {mb(b.size)}</span></li>
        {/each}
      </ul>
    {:else}
      <p class="quiet">This server carries no app files. A server started from the published image carries the apps of its own release.</p>
    {/if}
  {/if}
</section>

<style>
  section { display: grid; gap: var(--s2); min-width: 0; }
  h3 { margin: var(--s3) 0 0; font-size: var(--font-card); }
  .check { display: flex; gap: var(--s2); align-items: center; min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; overflow-wrap: anywhere; }
  ul { margin: 0; padding-left: var(--s4); }
</style>
