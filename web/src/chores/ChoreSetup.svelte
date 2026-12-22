<script lang="ts">
  // Make a chore: a repeating task plus who does it and how it is handed out.
  import { Api, ApiError, type ChoreSettings, type GroupMembership, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import { modeLabels, repeats, wallClock } from './labels';

  let { api, group, members, ondone, onclose }: { api: Api; group: GroupMembership; members: Member[]; ondone: () => void; onclose: () => void } = $props();

  const modes = ['shared', 'fixed', 'open', 'rotating', 'random', 'individual', 'collaborative'];
  const needsPeople = (m: string) => m === 'fixed' || m === 'rotating' || m === 'random' || m === 'individual';
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const soon = () => {
    const d = new Date();
    d.setDate(d.getDate() + 1);
    d.setHours(9, 0, 0, 0);
    const p = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
  };

  let title = $state('');
  let mode = $state('shared');
  let who = $state<string[]>([]);
  let repeat = $state('daily');
  let start = $state(soon());
  let dueHours = $state('24');
  let stars = $state('0');
  let approval = $state(false);
  let error = $state('');
  let busy = $state(false);

  const active = $derived(members.filter((m) => !m.suspended));
  const valid = $derived(title.trim() !== '' && start !== '' && (!needsPeople(mode) || who.length > 0) && (mode !== 'fixed' || who.length === 1));

  function toggle(id: string) {
    who = who.includes(id) ? who.filter((x) => x !== id) : mode === 'fixed' ? [id] : [...who, id];
  }

  async function save() {
    error = '';
    busy = true;
    try {
      const rule = repeats.find((r) => r.id === repeat)!.rule;
      const task = await api.createTask(group.groupId, { title: title.trim(), repeat: { rule }, audience: { kind: 'everyone' }, changeId: newChangeId() });
      const body: ChoreSettings = {
        mode: mode as ChoreSettings['mode'],
        members: needsPeople(mode) ? who : [],
        zone,
        start: wallClock(start),
        rule,
        dueAfterMinutes: Math.max(1, Math.round((Number(dueHours) || 24) * 60)),
        stars: Math.max(0, Math.min(1000, Number(stars) || 0)),
        requiresApproval: approval,
      };
      await api.saveChoreSettings(group.groupId, task.id, body);
      ondone();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save that.';
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={true} title="New chore" {onclose}>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <label class="f">What needs doing
    <input bind:value={title} maxlength="200" />
  </label>
  <label class="f">Who does it
    <select bind:value={mode} onchange={() => (who = [])}>{#each modes as m (m)}<option value={m}>{modeLabels[m]}</option>{/each}</select>
  </label>
  {#if needsPeople(mode)}
    <fieldset class="f">
      <legend>{mode === 'fixed' ? 'Which person' : 'Which people'}</legend>
      {#each active as m (m.membershipId)}
        <label class="check"><input type={mode === 'fixed' ? 'radio' : 'checkbox'} name="who" checked={who.includes(m.membershipId)} onchange={() => toggle(m.membershipId)} /> {m.displayName}</label>
      {/each}
    </fieldset>
  {/if}
  <label class="f">How often
    <select bind:value={repeat}>{#each repeats as r (r.id)}<option value={r.id}>{r.label}</option>{/each}</select>
  </label>
  <label class="f">First time
    <input type="datetime-local" bind:value={start} />
  </label>
  <label class="f">Hours to get it done
    <input type="number" min="1" max="720" bind:value={dueHours} />
  </label>
  <label class="f">Stars for doing it
    <input type="number" min="0" max="1000" bind:value={stars} />
  </label>
  <label class="check"><input type="checkbox" bind:checked={approval} /> A grown-up checks it before the stars are paid</label>
  <p class="quiet">Times are in {zone}.</p>
  {#snippet actions()}
    <Button {busy} disabled={!valid} onclick={() => void save()}>Save chore</Button>
    <Button variant="secondary" onclick={onclose}>Cancel</Button>
  {/snippet}
</Dialog>

<style>
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; border: 0; padding: 0; }
  legend { padding: 0; margin-bottom: var(--s1); }
  input:not([type='checkbox']):not([type='radio']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  input[type='checkbox'], input[type='radio'] { width: var(--control-min); height: var(--control-min); flex: none; }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); }
</style>
