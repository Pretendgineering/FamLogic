<script lang="ts">
  // A credential's webhooks: addresses the server tells when something happens. A message holds
  // ids and the kind of event only, so the address learns when something happened and which
  // kind, never what was in it. A server admin must list an address before it can be used.
  import { Api, ApiError, type Webhook } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';

  let { api, groupId, credentialId, live }: { api: Api; groupId: string; credentialId: string; live: boolean } = $props();

  const kindText: Record<string, string> = { 'task.completed': 'A task was finished', 'task.created': 'A task was made' };
  let list = $state<Webhook[]>([]);
  let kinds = $state<string[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  let url = $state('');
  let chosen = $state<string[]>(['task.completed']);
  let secret = $state('');
  let results = $state<Record<string, string>>({});

  const fail = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback);

  async function load() {
    error = '';
    try {
      const r = await api.webhooks(groupId, credentialId);
      list = r.webhooks;
      kinds = r.kinds;
      loaded = true;
    } catch (e) {
      error = fail(e, 'Could not load the webhooks.');
    }
  }
  async function add() {
    busy = 'add';
    error = '';
    try {
      const r = await api.createWebhook(groupId, credentialId, url.trim(), chosen);
      secret = r.secret;
      url = '';
      await load();
    } catch (e) {
      error = fail(e, 'Could not add the webhook.');
    } finally {
      busy = '';
    }
  }
  async function act(id: string, f: () => Promise<unknown>, fallback: string) {
    busy = id;
    error = '';
    try {
      await f();
      await load();
    } catch (e) {
      error = fail(e, fallback);
    } finally {
      busy = '';
    }
  }
  async function test(w: Webhook) {
    busy = w.id;
    error = '';
    try {
      results[w.id] = (await api.testWebhook(groupId, credentialId, w.id)).result;
      await load();
    } catch (e) {
      error = fail(e, 'Could not send the test.');
    } finally {
      busy = '';
    }
  }
  const toggle = (k: string) => (chosen = chosen.includes(k) ? chosen.filter((x) => x !== k) : [...chosen, k]);
  const when = (t?: string) => (t ? new Date(t).toLocaleString() : '');
</script>

<details ontoggle={(e) => { if ((e.currentTarget as HTMLDetailsElement).open && !loaded) void load(); }}>
  <summary>Webhooks</summary>
  <p class="hint">
    A webhook tells an address you choose when something happens, such as a task being finished. The address learns when it happened and which kind of
    event it was. It never receives the task itself, only its id, and each message is signed so the address can check it came from this server.
    A server admin has to list an address before it can be used.
  </p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && list.length === 0}<p class="hint">No webhooks.</p>{/if}
  <ul class="hooks" aria-label="Webhooks">
    {#each list as w (w.id)}
      <li>
        <strong class="url">{w.url}</strong>
        <span class="hint">{w.kinds.map((k) => kindText[k] ?? k).join(', ')}</span>
        {#if w.paused}<span class="warn">Paused: {w.pausedWhy}</span>{/if}
        {#if w.lastAt}<span class="hint">Last tried {when(w.lastAt)}: {w.lastResult}</span>{/if}
        {#if results[w.id]}<span class="hint">Test: {results[w.id]}</span>{/if}
        <div class="row">
          <Button variant="secondary" busy={busy === w.id} disabled={!live} onclick={() => void test(w)}>Send a test</Button>
          {#if w.paused}
            <Button variant="secondary" disabled={busy !== ''} onclick={() => void act(w.id, () => api.resumeWebhook(groupId, credentialId, w.id), 'Could not turn the webhook back on.')}>Turn back on</Button>
          {/if}
          <Button variant="danger" disabled={busy !== ''} onclick={() => void act(w.id, () => api.deleteWebhook(groupId, credentialId, w.id), 'Could not remove the webhook.')}>Remove</Button>
        </div>
      </li>
    {/each}
  </ul>
  {#if live}
    <form onsubmit={(e) => { e.preventDefault(); void add(); }}>
      <Field label="Address to tell (starts with https://)" bind:value={url} required />
      {#each kinds as k (k)}
        <label class="check"><input type="checkbox" checked={chosen.includes(k)} onchange={() => toggle(k)} /> {kindText[k] ?? k}</label>
      {/each}
      <Button type="submit" busy={busy === 'add'} disabled={url.trim() === '' || chosen.length === 0}>Add a webhook</Button>
    </form>
  {/if}
</details>

{#if secret}
  <Dialog open title="Keep this signing secret now" onclose={() => (secret = '')}>
    <p>Use this to check the signature on each message. It is shown once and cannot be looked up again.</p>
    <p class="secret" aria-label="Signing secret">{secret}</p>
    {#snippet actions()}
      <Button onclick={() => (secret = '')}>I have kept it</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .warn { color: var(--c-danger); font-size: var(--font-hint); }
  .hooks { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s3); }
  .hooks li { display: grid; gap: var(--s1); min-width: 0; }
  .url { overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { flex: none; width: 1.25rem; height: 1.25rem; min-height: 0; margin: 0; }
  .secret { font-family: monospace; word-break: break-all; padding: var(--s3); border: 1px solid var(--c-line); border-radius: var(--r-tile); user-select: all; }
</style>
