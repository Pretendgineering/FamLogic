<script lang="ts">
  // Make or change a profile card: the basics, and which account it belongs to.
  import { untrack } from 'svelte';
  import { Api, ApiError, type Member, type Profile } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';

  let { api, groupId, profile, members, taken, onsaved, ondelete, onclose }: {
    api: Api;
    groupId: string;
    profile: Profile | null;
    members: Member[];
    /** Membership ids that already have a card. */
    taken: string[];
    onsaved: (p: Profile) => void;
    ondelete: (p: Profile) => void;
    onclose: () => void;
  } = $props();

  // Opened fresh for each card, so the fields start from the card as it was then.
  const init = untrack(() => profile);
  let name = $state(init?.name ?? '');
  let preferred = $state(init?.preferredName ?? '');
  let pronouns = $state(init?.pronouns ?? '');
  let birthday = $state(init?.birthday.startsWith('--') ? '' : (init?.birthday ?? ''));
  let emoji = $state(init?.emoji ?? '');
  let color = $state(init?.color ?? '');
  let member = $state(init?.member ?? '');
  let isPet = $state(!!init?.species);
  let species = $state(init?.species ?? '');
  let busy = $state(false);
  let error = $state('');

  // A person can pick an account that has no card yet, or the one this card already has.
  const accounts = $derived(members.filter((m) => !taken.includes(m.membershipId) || m.membershipId === init?.member));

  async function save() {
    error = '';
    if (!name.trim()) {
      error = 'Give them a name.';
      return;
    }
    if (isPet && !species.trim()) {
      error = 'Say what kind of animal it is.';
      return;
    }
    busy = true;
    try {
      let saved: Profile;
      if (!profile) {
        saved = await api.createProfile(groupId, {
          name: name.trim(), preferredName: preferred || undefined, pronouns: pronouns || undefined, birthday: birthday || undefined,
          emoji: emoji || undefined, color: color || undefined, member: isPet ? undefined : member || undefined, species: isPet ? species.trim() : undefined, changeId: newChangeId(),
        });
      } else {
        saved = profile;
        const patch: Record<string, string> = {};
        if (name.trim() !== profile.name) patch.name = name.trim();
        if (preferred !== profile.preferredName) patch.preferredName = preferred;
        if (pronouns !== profile.pronouns) patch.pronouns = pronouns;
        if (birthday !== (profile.birthday.startsWith('--') ? '' : profile.birthday)) patch.birthday = birthday;
        if (emoji !== profile.emoji) patch.emoji = emoji;
        if (color !== profile.color) patch.color = color;
        if (isPet && species.trim() !== profile.species) patch.species = species.trim();
        if (Object.keys(patch).length) saved = await api.editProfile(groupId, profile.id, { baseRevision: profile.revision, changeId: newChangeId(), ...patch });
        if (!isPet && member !== saved.member) saved = await api.linkProfile(groupId, profile.id, saved.revision, member, newChangeId());
      }
      onsaved(saved);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this profile.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title={profile ? 'Change profile' : 'New profile'} {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <form onsubmit={(e) => { e.preventDefault(); void save(); }}>
    {#if !profile}
      <label class="check"><input type="checkbox" bind:checked={isPet} /> This is a pet</label>
    {/if}
    <label class="f">Name
      <input bind:value={name} required maxlength="100" />
    </label>
    {#if isPet}
      <label class="f">Kind of animal
        <input bind:value={species} maxlength="40" placeholder="Dog, cat, hens..." />
      </label>
    {/if}
    <label class="f">Preferred name
      <input bind:value={preferred} maxlength="100" />
    </label>
    <div class="row">
      <label class="f">Pronouns
        <input bind:value={pronouns} maxlength="60" />
      </label>
      <label class="f">Birthday
        <input type="date" bind:value={birthday} />
      </label>
    </div>
    <div class="row">
      <label class="f">Icon (one emoji)
        <input bind:value={emoji} maxlength="16" />
      </label>
      <label class="f">Colour
        <input type="color" value={color || '#3366aa'} oninput={(e) => (color = e.currentTarget.value)} />
      </label>
    </div>
    {#if !isPet}
    <label class="f">Signs in as
      <select bind:value={member}>
        <option value="">Nobody (no account)</option>
        {#each accounts as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <p class="hint">Linking an account later keeps everything written here.</p>
    {/if}
  </form>
  {#snippet actions()}
    <Button busy={busy} onclick={() => void save()}>Save</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    {#if profile}<Button variant="danger" onclick={() => ondelete(profile)}>Delete</Button>{/if}
  {/snippet}
</Dialog>

<style>
  form { display: grid; gap: var(--s3); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s3); }
  .row .f { flex: 1 1 10rem; }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  input, select {
    font: inherit;
    min-height: var(--control-min);
    width: 100%;
    box-sizing: border-box;
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: 0 var(--s2);
  }
  input[type='color'] { padding: var(--s1); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: 1.25rem; height: 1.25rem; }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
</style>
