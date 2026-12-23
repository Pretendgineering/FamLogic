<script lang="ts">
  // AI and API access: credentials a person makes for a script or an agent. A credential can
  // never do more than its maker, always expires and stops the moment it is paused or revoked.
  // Nothing exists until a person makes one, and a new one can only read until more is chosen.
  import { onMount } from 'svelte';
  import { Api, ApiError, type AgentCredential, type AgentScope, type GroupMembership } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import Webhooks from './Webhooks.svelte';

  let { api, group }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let list = $state<AgentCredential[]>([]);
  let scopes = $state<AgentScope[]>([]);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let making = $state(false);
  let name = $state('');
  let note = $state('');
  let days = $state('30');
  let picked = $state<Record<string, boolean>>({});
  let secret = $state<{ name: string; value: string } | null>(null);
  let copied = $state(false);

  const lifetimes = [
    { days: '1', label: '1 day' },
    { days: '7', label: '7 days' },
    { days: '30', label: '30 days' },
    { days: '90', label: '90 days' },
    { days: '365', label: '1 year' },
  ];
  const key = (area: string, action: string) => `${area}|${action}`;
  const when = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
  const statusText: Record<string, string> = { active: 'Active', suspended: 'Paused', expired: 'Expired', revoked: 'Revoked' };

  async function load() {
    try {
      const r = await api.agentCredentials(group.groupId);
      list = r.credentials;
      scopes = r.scopes;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load AI and API access.';
    } finally {
      loading = false;
    }
  }
  onMount(() => void load());

  function start() {
    name = '';
    note = '';
    days = '30';
    picked = {};
    making = true;
  }
  const chosen = $derived(Object.entries(picked).filter(([, v]) => v).map(([k]) => k));

  async function make() {
    busy = true;
    try {
      const expiresAt = new Date(Date.now() + Number(days) * 86400000).toISOString();
      const r = await api.createAgentCredential(group.groupId, {
        name: name.trim(),
        ...(note.trim() ? { note: note.trim() } : {}),
        expiresAt,
        grants: chosen.map((k) => ({ area: k.split('|')[0], action: k.split('|')[1] })),
      });
      making = false;
      copied = false;
      secret = { name: r.credential.name, value: r.secret };
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not make this credential.';
    } finally {
      busy = false;
    }
  }
  async function act(c: AgentCredential, a: 'suspend' | 'resume' | 'revoke') {
    busy = true;
    try {
      await api.agentCredentialAction(group.groupId, c.id, a);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change this credential.';
    } finally {
      busy = false;
    }
  }
  async function rotate(c: AgentCredential) {
    busy = true;
    try {
      const r = await api.rotateAgentCredential(group.groupId, c.id);
      copied = false;
      secret = { name: c.name, value: r.secret };
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not give this credential a new secret.';
    } finally {
      busy = false;
    }
  }
  async function copy() {
    if (!secret) return;
    try {
      await navigator.clipboard.writeText(secret.value);
      copied = true;
    } catch {
      copied = false;
    }
  }
</script>

<Card title="AI and API access in {group.groupName}">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <p class="hint">A credential lets a script or an agent act as you in {group.groupName}, and never as more than you. It starts with only what you choose, expires on a date you set and stops the moment you pause or revoke it. Nothing exists until you make one. Using a credential is still being built.</p>
  {#if loading}
    <Skeleton lines={3} />
  {:else}
    {#if list.length === 0}
      <EmptyState what="No credentials yet. Make one when you have a script or an agent to connect." />
    {/if}
    <ul class="creds" aria-label="Credentials">
      {#each list as c (c.id)}
        <li class="cred">
          <div class="top">
            <span class="name">{c.name}</span>
            <span class="tag {c.status}">{statusText[c.status] ?? c.status}</span>
          </div>
          {#if c.note}<p class="hint">{c.note}</p>{/if}
          <p class="hint">Expires {when(c.expiresAt)}. {c.lastUsedAt ? `Last used ${when(c.lastUsedAt)}.` : 'Never used.'}</p>
          <ul class="grants" aria-label="What it may do">
            {#each c.grants as g (g.area + g.action)}
              <li>{g.label}{#if !g.holds} <span class="warn">You no longer have this right, so the credential does not either.</span>{/if}</li>
            {/each}
          </ul>
          {#if c.events.length > 0}
            <details>
              <summary>History</summary>
              <ul class="hist">
                {#each c.events as e, i (i)}<li>{e.kind[0].toUpperCase() + e.kind.slice(1)} on {when(e.at)}</li>{/each}
              </ul>
            </details>
          {/if}
          {#if c.status === 'active' || c.status === 'suspended'}
            <Webhooks {api} groupId={group.groupId} credentialId={c.id} live={c.status === 'active'} />
            <div class="row">
              {#if c.status === 'active'}
                <Button variant="secondary" disabled={busy} onclick={() => void act(c, 'suspend')}>Pause</Button>
              {:else}
                <Button variant="secondary" disabled={busy} onclick={() => void act(c, 'resume')}>Resume</Button>
              {/if}
              <Button variant="secondary" disabled={busy} onclick={() => void rotate(c)}>New secret</Button>
              <Button variant="danger" disabled={busy} onclick={() => void act(c, 'revoke')}>Revoke</Button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    <Button onclick={start}>Make a credential</Button>
  {/if}
</Card>

{#if making}
  <Dialog open title="Make a credential" onclose={() => (making = false)}>
    <Field label="Name" bind:value={name} required />
    <Field label="Note (optional)" bind:value={note} />
    <p class="hint">Choose what it may do. You can only give what you have yourself. Nothing is chosen until you pick it.</p>
    {#each scopes as s (s.area)}
      <div class="scope" role="group" aria-label={s.label}>
        <span class="name">{s.label}</span>
        {#each s.actions as a (a.action)}
          <label class="check"><input type="checkbox" bind:checked={picked[key(s.area, a.action)]} /> {a.label}</label>
        {/each}
      </div>
    {/each}
    <label class="f">Expires after
      <select bind:value={days}>
        {#each lifetimes as l (l.days)}<option value={l.days}>{l.label}</option>{/each}
      </select>
    </label>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (making = false)}>Cancel</Button>
      <Button disabled={busy || !name.trim() || chosen.length === 0} onclick={() => void make()}>Make it</Button>
    {/snippet}
  </Dialog>
{/if}

{#if secret}
  <Dialog open title="Keep this secret now" onclose={() => (secret = null)}>
    <p>This is the secret for {secret.name}. It is shown once and cannot be looked up again. Anyone who has it can do what the credential may do.</p>
    <p class="secret" aria-label="Secret">{secret.value}</p>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => void copy()}>{copied ? 'Copied' : 'Copy'}</Button>
      <Button onclick={() => (secret = null)}>I have kept it</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .creds { list-style: none; margin: var(--s3) 0; padding: 0; display: grid; gap: var(--s3); }
  .cred { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s3); display: grid; gap: var(--s1); }
  .top { display: flex; justify-content: space-between; gap: var(--s2); align-items: center; }
  .name { font-weight: 600; }
  .tag { font-size: var(--font-hint); border: 1px solid var(--c-line); border-radius: var(--r-badge); padding: 0 var(--s2); }
  .tag.revoked, .tag.expired { color: var(--c-muted); }
  .grants, .hist { margin: 0; padding-left: var(--s4); }
  .warn { color: var(--c-danger); font-size: var(--font-hint); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s2); }
  .scope { display: grid; gap: var(--s1); margin: var(--s2) 0; }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { flex: none; width: 1.25rem; height: 1.25rem; min-height: 0; margin: 0; }
  .f { display: grid; gap: var(--s1); }
  .secret { font-family: monospace; word-break: break-all; padding: var(--s3); border: 1px solid var(--c-line); border-radius: var(--r-tile); user-select: all; }
</style>
