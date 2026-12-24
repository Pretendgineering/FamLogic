<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type GroupPreset, type Profile, type InvitationStatus, type Member } from '../api/client';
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

  let profiles = $state<Profile[]>([]);
  let open = $state('');

  const palette = ['#8e24aa', '#d81bd8', '#26c6da', '#ef6c00', '#2e7d32', '#1565c0', '#c62828', '#6d4c41'];
  const colorOf = (m: Member, i: number): string => {
    const p = profiles.find((x) => x.member === m.membershipId);
    return p && /^#[0-9a-fA-F]{6}$/.test(p.color) ? p.color : palette[i % palette.length];
  };
  // White on a light badge would not read, so the letter goes dark when the colour is light.
  const inkOf = (hex: string): string => {
    const n = parseInt(hex.slice(1), 16);
    const l = 0.2126 * ((n >> 16) & 255) + 0.7152 * ((n >> 8) & 255) + 0.0722 * (n & 255);
    return l > 150 ? '#1b1b1b' : '#ffffff';
  };
  const letter = (m: Member): string => Array.from(m.displayName.trim())[0]?.toUpperCase() || '?';

  const sections = [
    { title: 'Adults', note: 'Everything for themselves; others\' personal things only when shared with them.', ids: ['adult', 'grandparent'] },
    { title: 'Older children', note: 'Sign in with a password. A parent sets what they can use.', ids: ['teenager', 'older_child'] },
    { title: 'Younger children', note: 'Use the family\'s devices. A parent sets what they can use.', ids: ['younger_child'] },
  ];
  const rest = 'Friends and others';
  const bucket = (m: Member): string => {
    if (m.isGroupAdmin) return 'Adults';
    const hit = sections.find((s) => m.preset && s.ids.includes(m.preset));
    return hit ? hit.title : m.preset ? rest : 'Adults';
  };
  const roleLabel = (m: Member): string => (m.isGroupAdmin ? 'Group admin' : (presets.find((p) => p.id === m.preset)?.label ?? ''));
  const grouped = $derived(
    [...sections.map((s) => ({ ...s })), { title: rest, note: 'People who see only what is shared with them.', ids: [] as string[] }]
      .map((s) => ({ ...s, list: members.filter((m) => bucket(m) === s.title) }))
      .filter((s) => s.list.length > 0),
  );

  const pending = $derived(invites.filter((i) => i.status === 'pending'));

  async function load() {
    try {
      members = (await api.members(group.groupId)).members;
      profiles = await api.profiles(group.groupId).then((r) => r.profiles, () => []);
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

<div class="family">
<Card title="People in {group.groupName}">
  {#each grouped as sec (sec.title)}
    <section class="sec">
      <h3>{sec.title}</h3>
      <p class="note">{sec.note}</p>
      <ul class="members">
        {#each sec.list as m (m.membershipId)}
          {@const col = colorOf(m, members.indexOf(m))}
          {@const canSet = group.isGroupAdmin && !!m.preset && !m.isGroupAdmin && !m.awaitingApproval}
          <li>
            <button type="button" class="who" aria-expanded={open === m.membershipId} aria-controls="p-{m.membershipId}" onclick={() => (open = open === m.membershipId ? '' : m.membershipId)}>
              <span class="badge" style:background={col} style:color={inkOf(col)} aria-hidden="true">{letter(m)}</span>
              <span class="name">{m.displayName}</span>
              {#if roleLabel(m)}<span class="pill">{roleLabel(m)}</span>{/if}
              <span class="chev" aria-hidden="true">{open === m.membershipId ? '\u25B4' : '\u25BE'}</span>
            </button>
            {#if open === m.membershipId || m.awaitingApproval}
              <div class="detail" id="p-{m.membershipId}">
                {#if m.awaitingApproval}
                  <span class="tag">Waiting for approval</span>
                  <span class="actions">
                    <Button onclick={() => approve(m)}>Approve</Button>
                    <Button variant="secondary" onclick={() => decline(m)}>Decline</Button>
                  </span>
                {:else if m.suspended}<span class="tag">Suspended</span>{/if}
                {#if m.isGroupAdmin}<span class="quiet">Group admins can invite people and set roles.</span>{/if}
                {#if m.awayUntil}<span class="quiet">Away until {m.awayUntil}</span>{/if}
                {#if canSet}
                  <label class="role">
                    <span>Role of {m.displayName}</span>
                    <select value={m.preset} onchange={(e) => setPreset(m, e.currentTarget.value)}>
                      {#each presets as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
                    </select>
                  </label>
                {:else if !m.isGroupAdmin && !m.suspended && !m.awaitingApproval && !m.awayUntil}
                  <span class="quiet">Only a Group admin changes a role.</span>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/each}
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
<aside class="groups" aria-label="Groups">
  <h3>Groups</h3>
  <p class="note">People who see each other, such as Family or Grandparents. Everyone only sees people they share a group with.</p>
  <div class="gname">{group.groupName}</div>
  <div class="quiet">{members.length} {members.length === 1 ? 'person' : 'people'}</div>
</aside>
</div>

<style>
  .family { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr); gap: var(--s4); align-items: start; }
  @media (max-width: 720px) { .family { grid-template-columns: minmax(0, 1fr); } }
  .groups { background: var(--c-surface); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s4); }
  .groups h3 { margin: 0 0 var(--s2); font-size: var(--font-hint); letter-spacing: .06em; text-transform: uppercase; color: var(--c-muted); }
  .gname { font-family: var(--serif); font-weight: 700; font-size: var(--font-body); margin-top: var(--s3); }
  .sec + .sec { border-top: 1px solid var(--c-line); margin-top: var(--s3); padding-top: var(--s3); }
  .sec h3 { margin: 0; font-size: var(--font-body); color: var(--c-text); }
  .note, .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: var(--s1) 0 var(--s2); }
  .who { display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: var(--control-min); background: none; border: 0; padding: var(--s1) 0; font: inherit; color: inherit; cursor: pointer; text-align: left; }
  .badge { flex: none; width: 2rem; height: 2rem; border-radius: 50%; display: inline-grid; place-items: center; font-weight: 700; }
  .who .name { font-family: var(--serif); }
  .pill { margin-left: auto; font-size: var(--font-hint); background: var(--c-surface-2); color: var(--c-muted); border-radius: var(--r-badge); padding: 0 var(--s2); }
  .chev { color: var(--c-muted); }
  .detail { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); padding: 0 0 var(--s2) calc(2rem + var(--s3)); }
  .detail .quiet { margin: 0; }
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
