<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api }: { api: Api } = $props();
  let hosts = $state<string[]>([]);
  let loaded = $state(false);
  let host = $state('');
  let error = $state('');
  let busy = $state('');

  async function run(id: string, f: () => Promise<{ hosts: string[] }>) {
    error = '';
    busy = id;
    try {
      hosts = (await f()).hosts;
      loaded = true;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not reach the server.';
    } finally {
      busy = '';
    }
  }
  onMount(() => run('', () => api.outboundHosts()));
</script>

<Card title="Addresses for Immich pictures">
  <p class="quiet">
    Picture frames can show pictures from an Immich shared link. The server calls only the addresses listed here, so until you add one it calls nothing.
    List the host name or address of your Immich, with no port or path. It may be on your home network. A redirect or a changed DNS answer never gets
    the server past this list. Taking an address off stops its pictures at once and drops the copies the server kept.
  </p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && hosts.length === 0}<p class="quiet">No addresses are allowed.</p>{/if}
  <ul>
    {#each hosts as h (h)}
      <li>
        <strong>{h}</strong>
        <Button variant="secondary" busy={busy === h} onclick={() => run(h, () => api.removeOutboundHost(h))}>Take {h} off the list</Button>
      </li>
    {/each}
  </ul>
  <form onsubmit={(e) => { e.preventDefault(); void run('add', () => api.allowOutboundHost(host.trim())).then(() => { if (!error) host = ''; }); }}>
    <Field label="Host name or address (for example photos.home.example)" bind:value={host} required />
    <Button type="submit" busy={busy === 'add'} disabled={host.trim() === ''}>Allow this address</Button>
  </form>
</Card>

<style>
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0 0 var(--s2); }
  ul { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); overflow-wrap: anywhere; min-width: 0; }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); }
</style>
