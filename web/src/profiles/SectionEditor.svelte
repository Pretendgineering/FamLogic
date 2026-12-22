<script lang="ts">
  // Add or change one section of a card: its details and who may read it.
  import { untrack } from 'svelte';
  import { Api, ApiError, type Member, type Profile, type ProfileSection } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { kindInfo, sectionTitle, type SectionKind } from './kinds';

  let { api, groupId, profile, section, kind, members, onsaved, ondelete, onclose }: {
    api: Api;
    groupId: string;
    profile: Profile;
    section: ProfileSection | null;
    kind: SectionKind;
    members: Member[];
    onsaved: () => void;
    ondelete: (s: ProfileSection) => void;
    onclose: () => void;
  } = $props();

  const init = untrack(() => section);
  const info = kindInfo(untrack(() => kind));
  let title = $state(init?.title ?? '');
  let fields = $state<{ id?: string; label: string; value: string }[]>(
    init ? init.fields.map((f) => ({ id: f.id, label: f.label, value: f.value })) : info.starters.slice(0, 3).map((label) => ({ label, value: '' })),
  );
  // 'default' keeps what the kind starts with (a new section) or what it has now.
  let who = $state<'default' | 'everyone' | 'chosen'>('default');
  let chosen = $state<string[]>(init?.audience.kind === 'selected' || init?.audience.kind === 'select_all' ? [...(init.audience.ids ?? [])] : []);
  let busy = $state(false);
  let error = $state('');

  // Everyone but the person it is about: they never read their own gift ideas.
  const people = $derived(kind === 'gifts' ? members.filter((m) => m.membershipId !== profile.member) : members);
  const toggle = (id: string) => (chosen = chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id]);

  async function save() {
    error = '';
    if (kind === 'custom' && !title.trim()) {
      error = 'Give this section a title.';
      return;
    }
    if (who === 'chosen' && chosen.length === 0) {
      error = 'Choose at least one person, or pick everyone.';
      return;
    }
    busy = true;
    try {
      const list = fields.filter((f) => f.label.trim() || f.value.trim()).map((f) => ({ id: f.id, label: f.label.trim() || 'Note', value: f.value }));
      const audience = who === 'everyone' ? { kind: 'everyone' as const } : who === 'chosen' ? { kind: 'selected' as const, ids: chosen } : undefined;
      if (!section) {
        await api.addProfileSection(groupId, profile.id, { kind, title: title.trim() || undefined, fields: list, audience, changeId: newChangeId() });
      } else {
        await api.editProfileSection(groupId, section.id, { baseRevision: section.revision, changeId: newChangeId(), title: kind === 'custom' ? title.trim() : undefined, fields: list });
        if (audience) await api.setProfileSectionAudience(groupId, section.id, audience);
      }
      onsaved();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this section.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title={section ? `Change ${sectionTitle(section)}` : `Add ${info.label.toLowerCase()}`} {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <form onsubmit={(e) => { e.preventDefault(); void save(); }}>
    {#if kind === 'custom'}
      <label class="f">Title
        <input bind:value={title} maxlength="80" required />
      </label>
    {/if}
    {#each fields as f, i (i)}
      <div class="detail">
        <label class="f">Label
          <input aria-label="Label {i + 1}" bind:value={f.label} maxlength="80" />
        </label>
        <label class="f">Detail
          <textarea aria-label="Detail {i + 1}" bind:value={f.value} rows="2" maxlength="2000"></textarea>
        </label>
        <button type="button" class="small" onclick={() => (fields = fields.filter((_, j) => j !== i))}>Remove<span class="sr"> detail {i + 1}</span></button>
      </div>
    {/each}
    <button type="button" class="small" onclick={() => (fields = [...fields, { label: '', value: '' }])}>Add a detail</button>

    <fieldset>
      <legend>Who can see this</legend>
      <label class="check"><input type="radio" bind:group={who} value="default" /> {section ? 'As it is now' : info.who}</label>
      {#if kind !== 'gifts'}<label class="check"><input type="radio" bind:group={who} value="everyone" /> Everyone in the group</label>{/if}
      <label class="check"><input type="radio" bind:group={who} value="chosen" /> Only the people I choose</label>
      {#if who === 'chosen'}
        <div class="people">
          {#each people as m (m.membershipId)}
            <label class="check"><input type="checkbox" checked={chosen.includes(m.membershipId)} onchange={() => toggle(m.membershipId)} /> {m.displayName}</label>
          {/each}
        </div>
      {/if}
    </fieldset>
  </form>
  {#snippet actions()}
    <Button busy={busy} onclick={() => void save()}>Save</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
    {#if section}<Button variant="danger" onclick={() => ondelete(section)}>Delete section</Button>{/if}
  {/snippet}
</Dialog>

<style>
  form { display: grid; gap: var(--s3); }
  .detail { display: grid; gap: var(--s2); padding-bottom: var(--s3); border-bottom: 1px solid var(--c-line); }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  input:not([type='radio']):not([type='checkbox']), textarea {
    font: inherit;
    width: 100%;
    box-sizing: border-box;
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    padding: var(--s2);
    min-height: var(--control-min);
  }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s1); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: 1.25rem; height: 1.25rem; flex: none; }
  .people { margin-left: var(--s4); }
  .small {
    font: inherit;
    justify-self: start;
    min-height: var(--control-min);
    background: transparent;
    color: var(--c-accent);
    border: 2px solid var(--c-line);
    border-radius: var(--r-button);
    padding: 0 var(--s3);
    cursor: pointer;
  }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
