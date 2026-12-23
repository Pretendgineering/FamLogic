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
  onMount(() => run('', () => api.webhookHosts()));
</script>

<Card title="Addresses for webhooks">
  <p class="quiet">
    A webhook tells an address when something happens, for a credential's owner. The server sends only to the addresses listed here, so until you add one it
    sends nothing. List the host name or address, with no port or path. Plain http is used only for an address on your home network; the server never
    sends to itself, and a redirect never gets past this list. Each message holds ids and the kind of event, so the address learns when something happened and
    which kind. Taking an address off pauses every webhook that pointed at it.
  </p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && hosts.length === 0}<p class="quiet">No addresses are allowed.</p>{/if}
  <ul>
    {#each hosts as h (h)}
      <li>
        <strong>{h}</strong>
        <Button variant="secondary" busy={busy === h} onclick={() => run(h, () => api.removeWebhookHost(h))}>Take {h} off the webhook list</Button>
      </li>
    {/each}
  </ul>
  <form onsubmit={(e) => { e.preventDefault(); void run('add', () => api.allowWebhookHost(host.trim())).then(() => { if (!error) host = ''; }); }}>
    <Field label="Host name or address (for example photos.home.example)" bind:value={host} required />
    <Button type="submit" busy={busy === 'add'} disabled={host.trim() === ''}>Allow this address for webhooks</Button>
  </form>
</Card>

<style>
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0 0 var(--s2); }
  ul { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); overflow-wrap: anywhere; min-width: 0; }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); }
</style>
