<script lang="ts">
  // The vault: shared tasks kept as readable Markdown notes in a folder on the
  // server. For Group Admins: who edits made there run as, and edits that were
  // not applied, with the reason.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Member, type VaultStatus } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let status = $state<VaultStatus | null>(null);
  let members = $state<Member[]>([]);
  let error = $state('');
  let busy = $state(false);
  let choice = $state('');

  const who = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));

  async function load() {
    try {
      status = await api.vault(group.groupId);
      choice = status.editorMembershipId;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the vault settings.';
    }
  }
  onMount(async () => {
    try {
      members = (await api.members(group.groupId)).members.filter((m) => !m.suspended);
    } catch {
      /* the editor is shown by id if names are missing */
    }
    await load();
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function save() {
    busy = true;
    try {
      status = await api.setVaultEditor(group.groupId, choice);
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not change the editor.';
    } finally {
      busy = false;
    }
  }
  async function handled(id: string) {
    try {
      await api.resolveVaultReview(group.groupId, id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not mark this handled.';
    }
  }
</script>

<Card title="Vault">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if !status}
    <Skeleton lines={3} />
  {:else}
    <p class="hint">Shared tasks are kept as readable notes in the vault folder on the server. Changes made to a note there run as the person you choose, with that person's permissions. Who owns a task, who can see it and what is ticked off are changed in the app.</p>
    <label class="f">Edits in the vault run as
      <select bind:value={choice}>
        <option value="">Nobody (read-only copy)</option>
        {#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <p class="hint">With nobody chosen, edits made in the vault are not applied; they are kept here for review.</p>
    <div class="row">
      <Button busy={busy} onclick={() => void save()} disabled={choice === status.editorMembershipId}>Save</Button>
    </div>
    {#if status.editorMembershipId}
      <p class="hint">Currently {who.get(status.editorMembershipId) ?? 'a member'}.</p>
    {/if}
    <h3>Edits waiting for review</h3>
    {#if status.reviews.length === 0}
      <p class="hint">Nothing is waiting.</p>
    {:else}
      <ul class="reviews" aria-label="Edits waiting for review">
        {#each status.reviews as r (r.id)}
          <li>
            <strong>{r.path}</strong>
            <p>{r.reason}</p>
            <p class="hint">Your version is kept at {r.copyPath}</p>
            <Button variant="secondary" onclick={() => void handled(r.id)}>Mark handled<span class="sr"> {r.path}</span></Button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</Card>

<style>
  h3 { margin: var(--s3) 0 var(--s2); font-size: var(--font-body); }
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .f { display: grid; gap: var(--s1); margin: var(--s3) 0; }
  select {
    font: inherit;
    width: 100%;
    box-sizing: border-box;
    min-height: var(--control-min);
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
  .row { display: flex; gap: var(--s2); margin-bottom: var(--s2); }
  .reviews { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s3); }
  .reviews li { border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); display: grid; gap: var(--s1); }
  .reviews p { margin: 0; overflow-wrap: anywhere; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
