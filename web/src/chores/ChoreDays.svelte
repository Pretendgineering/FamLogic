<script lang="ts">
  // Change which kinds of day a chore follows. Only the three day fields change; everything else is saved as it was.
  import { Api, ApiError, type ChoreSettings, type GroupMembership } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';

  let { api, group, choreId, title, ondone, onclose }: { api: Api; group: GroupMembership; choreId: string; title: string; ondone: () => void; onclose: () => void } = $props();

  let settings = $state<ChoreSettings | null>(null);
  let onlyKinds = $state<string[]>([]);
  let exceptKinds = $state<string[]>([]);
  let essential = $state(false);
  let dayKinds = $state<{ id: string; name: string }[]>([]);
  let error = $state('');
  let busy = $state(false);
  const flip = (list: string[], id: string) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);

  $effect(() => {
    void (async () => {
      try {
        const s = await api.choreSettings(group.groupId, choreId);
        settings = s;
        onlyKinds = [...(s.onlyKinds ?? [])];
        exceptKinds = [...(s.exceptKinds ?? [])];
        essential = s.essential ?? false;
        dayKinds = await api.dayKinds(group.groupId).then((l) => l.profiles.map((p) => ({ id: p.id, name: p.name }))).catch(() => []);
      } catch (e) {
        error = e instanceof ApiError ? e.message : 'Could not open that chore.';
      }
    })();
  });

  async function save() {
    if (!settings) return;
    error = '';
    busy = true;
    try {
      await api.saveChoreSettings(group.groupId, choreId, { ...settings, onlyKinds, exceptKinds, essential });
      ondone();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title="Days for {title}" {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if settings}
    {#if dayKinds.length > 0}
      <fieldset>
        <legend>Only on days that are (none ticked means every day)</legend>
        {#each dayKinds as k (k.id)}
          <label class="check"><input type="checkbox" checked={onlyKinds.includes(k.id)} onchange={() => (onlyKinds = flip(onlyKinds, k.id))} /> {k.name}</label>
        {/each}
      </fieldset>
      <fieldset>
        <legend>Not on days that are</legend>
        {#each dayKinds as k (k.id)}
          <label class="check"><input type="checkbox" checked={exceptKinds.includes(k.id)} onchange={() => (exceptKinds = flip(exceptKinds, k.id))} /> {k.name}</label>
        {/each}
      </fieldset>
    {/if}
    <label class="check"><input type="checkbox" bind:checked={essential} /> Essential: no kind of day stops it (animal care, medication)</label>
  {/if}
  {#snippet actions()}
    <Button {busy} disabled={!settings} onclick={() => void save()}>Save</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
  {/snippet}
</Dialog>

<style>
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  input[type='checkbox'] { width: var(--control-min); height: var(--control-min); flex: none; }
  fieldset { border: 0; padding: 0; margin: 0 0 var(--s3); }
  legend { padding: 0; margin-bottom: var(--s1); }
</style>
