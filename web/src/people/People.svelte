<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type GroupPreset, type InvitationStatus, type Member } from '../api/client';
  import { joinLink } from '../lib/join';
  import Card from '../ui/Card.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let members = $state<Member[]>([]);
  let presets = $state<GroupPreset[]>([]);
  let invites = $state<InvitationStatus[]>([]);
  let link = $state('');
  let copied = $state(false);
  let error = $state('');
  let busy = $state(false);
  let startRole = $state('friend');
  let needsApproval = $state(false);

  const pending = $derived(invites.filter((i) => i.status === 'pending'));

  async function load() {
    try {
      members = (await api.members(group.groupId)).members;
      if (group.isGroupAdmin) {
        [presets, invites] = await Promise.all([
          api.presets(group.groupId).then((r) => r.presets),
          api.invitations(group.groupId).then((r) => r.invitations),
        ]);
      }
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Something went wrong.';
    }
  }

  async function invite() {
    busy = true;
    copied = false;
    try {
      const inv = await api.createInvitation(group.groupId, { preset: startRole, needsApproval });
      link = joinLink(location.origin, inv.token);
      invites = (await api.invitations(group.groupId)).invitations;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      copied = true;
    } catch {
      copied = false; // the link stays selectable in the box
    }
  }

  async function revoke(id: string) {
    try {
      await api.revokeInvitation(id);
      link = '';
      invites = (await api.invitations(group.groupId)).invitations;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    }
  }

  async function approve(m: Member) {
    try {
      await api.approveMember(group.groupId, m.membershipId);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    }
  }

  async function decline(m: Member) {
    try {
      await api.removeMember(group.groupId, m.membershipId);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
    }
  }

  async function setPreset(m: Member, preset: string) {
    try {
      await api.setMemberPreset(group.groupId, m.membershipId, preset);
      members = members.map((x) => (x.membershipId === m.membershipId ? { ...x, preset } : x));
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Something went wrong.';
      await load();
    }
  }

  onMount(load);
  $effect(() => {
    refresh;
    void load();
  });
</script>

<Card title="People in {group.groupName}">
  <ul class="members">
    {#each members as m (m.membershipId)}
      <li>
        <span class="name">{m.displayName}</span>
        {#if m.isGroupAdmin}<span class="tag">Group admin</span>{/if}
        {#if m.awaitingApproval}
          <span class="tag">Waiting for approval</span>
          <span class="actions">
            <Button onclick={() => approve(m)}>Approve</Button>
            <Button variant="secondary" onclick={() => decline(m)}>Decline</Button>
          </span>
        {:else if m.suspended}<span class="tag">Suspended</span>{/if}
        {#if group.isGroupAdmin && m.preset && !m.isGroupAdmin && !m.awaitingApproval}
          <label class="role">
            <span class="sr">Role of {m.displayName}</span>
            <select value={m.preset} onchange={(e) => setPreset(m, e.currentTarget.value)}>
              {#each presets as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
            </select>
          </label>
        {/if}
      </li>
    {/each}
  </ul>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if group.isGroupAdmin}
    <h3>Invite someone</h3>
    <div class="invite">
      <label class="pick">
        <span>They start as</span>
        <select bind:value={startRole}>
          {#each presets as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
        </select>
      </label>
      <label class="pick">
        <span>Getting in</span>
        <select bind:value={needsApproval}>
          <option value={false}>Straight away</option>
          <option value={true}>After I approve them</option>
        </select>
      </label>
      <div class="row"><Button onclick={invite} busy={busy}>Make invitation link</Button></div>
    </div>
    {#if link}
      <div class="link">
        <p>Send this link to one person. It works once and lasts 7 days.</p>
        <input readonly value={link} aria-label="Invitation link" onfocus={(e) => e.currentTarget.select()} />
        <Button variant="secondary" onclick={copy}>{copied ? 'Copied' : 'Copy link'}</Button>
      </div>
    {/if}
    {#if pending.length > 0}
      <h3>Waiting to be used</h3>
      <ul class="pending">
        {#each pending as i (i.id)}
          <li>
            <span>{presets.find((p) => p.id === i.preset)?.label ?? i.preset}{i.needsApproval ? ', needs approval' : ''}, expires {new Date(i.expiresAt).toLocaleDateString()}</span>
            <Button variant="secondary" onclick={() => revoke(i.id)}>Cancel</Button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</Card>

<style>
  ul {
    list-style: none;
    margin: 0 0 var(--s4);
    padding: 0;
    display: grid;
    gap: var(--s2);
  }
  .members li,
  .pending li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s3);
    min-height: var(--control-min);
  }
  .name {
    font-weight: 700;
  }
  .tag {
    font-size: var(--font-hint);
    color: var(--c-muted);
    border: 1px solid var(--c-line);
    border-radius: var(--r-badge);
    padding: 0 var(--s2);
  }
  .role {
    margin-left: auto;
    max-width: 100%;
  }
  .pending li span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  select,
  input {
    max-width: 100%;
    font: inherit;
    min-height: var(--control-min);
    color: var(--c-text);
    background: var(--c-surface);
    border: 2px solid var(--c-line);
    border-radius: var(--r-button);
    padding: 0 var(--s3);
  }
  input {
    width: 100%;
    box-sizing: border-box;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
  }
  .invite {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
  }
  .pick {
    display: grid;
    min-width: 0;
    gap: var(--s1);
  }
  .actions {
    display: flex;
    gap: var(--s2);
    margin-left: auto;
  }
  .pick select {
    width: 100%;
  }
  .link {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s2);
    margin-top: var(--s3);
  }
  h3 {
    margin: var(--s4) 0 var(--s2);
    font-size: var(--font-body);
    color: var(--c-muted);
  }
  .row {
    display: flex;
    gap: var(--s3);
  }
</style>
