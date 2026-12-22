<script lang="ts">
  // Calendar apps (DAVx5, iPhone, Thunderbird) that read and change my
  // calendars. Each gets its own app password, which opens calendars only and
  // is shown once. The main password is never used.
  import { onMount } from 'svelte';
  import { Api, ApiError, type AppPassword } from '../api/client';
  import { feedUrl } from '../lib/download';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, onclose }: { api: Api; onclose: () => void } = $props();

  let list = $state<AppPassword[]>([]);
  let name = $state('');
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let fresh = $state<{ name: string; secret: string; username: string; address: string } | null>(null);
  let copied = $state('');

  const when = (s?: string) => (s ? new Date(s).toLocaleString() : 'never used');

  async function load() {
    try {
      list = (await api.appPasswords()).appPasswords;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your calendar apps.';
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function make(e: SubmitEvent) {
    e.preventDefault();
    if (!name.trim()) return;
    busy = true;
    error = '';
    copied = '';
    try {
      const r = await api.createAppPassword(name.trim());
      fresh = { name: r.appPassword.name, secret: r.secret, username: r.username, address: feedUrl(r.davPath, window.location.origin) };
      name = '';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not make an app password.';
    } finally {
      busy = false;
    }
  }
  async function stop(id: string) {
    error = '';
    try {
      await api.revokeAppPassword(id);
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not stop it.';
    }
  }
  async function copy(label: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = label;
    } catch {
      copied = '';
    }
  }
</script>

<Dialog open={true} title="Calendar apps" {onclose}>
  {#snippet children()}
    <p class="quiet">Connect a calendar app so it can read and change your calendars, with what you can see and do in FamLogic and nothing more. Each app gets its own app password, which opens calendars only. Stop one here at any time.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if fresh}
      <div class="fresh" role="status">
        <p><strong>{fresh.name}</strong>: put these in the app now. The password is not shown again.</p>
        <label class="f">Server address<input readonly value={fresh.address} onfocus={(e) => e.currentTarget.select()} /></label>
        <label class="f">Username<input readonly value={fresh.username} onfocus={(e) => e.currentTarget.select()} /></label>
        <label class="f">App password<input readonly value={fresh.secret} onfocus={(e) => e.currentTarget.select()} /></label>
        <Button variant="secondary" onclick={() => copy('password', fresh!.secret)}>{copied === 'password' ? 'Copied' : 'Copy password'}</Button>
      </div>
    {/if}
    <form onsubmit={make}>
      <Field label="Name the app, for example Phone calendar" bind:value={name} required />
      <Button type="submit" {busy}>Make an app password</Button>
    </form>
    {#if loading}
      <Skeleton lines={2} />
    {:else if list.length > 0}
      <ul>
        {#each list as a (a.id)}
          <li>
            <span><strong>{a.name}</strong> <span class="quiet">{when(a.lastUsedAt)}</span></span>
            <Button variant="danger" onclick={() => stop(a.id)}>Stop</Button>
          </li>
        {/each}
      </ul>
    {/if}
  {/snippet}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: var(--s3);
    margin: var(--s3) 0;
  }
  .f {
    display: flex;
    flex-direction: column;
    gap: var(--s1);
  }
  input {
    font: inherit;
    min-height: var(--control-min);
    padding: var(--s2) var(--s3);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
  }
  .fresh {
    display: flex;
    flex-direction: column;
    gap: var(--s2);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    padding: var(--s3);
    margin: var(--s3) 0;
  }
  .fresh p {
    margin: 0;
  }
  ul {
    list-style: none;
    padding: 0;
    margin: var(--s3) 0 0;
    display: grid;
    gap: var(--s2);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s2) var(--s3);
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
