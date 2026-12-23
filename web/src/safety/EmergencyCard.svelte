<script lang="ts">
  // My emergency card: short lists I choose myself, and exactly who may read it. Being an admin or an
  // adult gives no right to read it. Each read by someone else is listed here for me. It is sealed on the
  // server. It is information for a person who is helping, not a promise that anyone will.
  import { onMount } from 'svelte';
  import { Api, ApiError, type EmergencyCard, type GroupMembership, type Member, type SafetyPerson } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import { itemsToLines, linesToItems, viewLine } from './words';

  let { api, group, members }: { api: Api; group: GroupMembership; members: Member[] } = $props();

  let card = $state<EmergencyCard | null>(null);
  let conditions = $state('');
  let allergies = $state('');
  let medications = $state('');
  let notes = $state('');
  let lockScreen = $state(false);
  let viewers = $state<string[]>([]);
  let shared = $state<SafetyPerson[]>([]);
  let opened = $state<EmergencyCard | null>(null);
  let busy = $state('');
  let note = $state('');
  let error = $state('');

  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));

  function fill(c: EmergencyCard) {
    card = c;
    conditions = itemsToLines(c.conditions);
    allergies = itemsToLines(c.allergies);
    medications = itemsToLines(c.medications);
    notes = c.notes;
    lockScreen = c.lockScreen;
    viewers = (c.viewers ?? []).map((v) => v.membershipId);
  }

  async function load() {
    try {
      const [c, s] = await Promise.all([api.myEmergencyCard(group.groupId), api.sharedEmergencyCards(group.groupId)]);
      fill(c);
      shared = s.people;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not load.';
    }
  }
  onMount(() => void load());

  async function act(key: string, fn: () => Promise<unknown>, done: string) {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      note = done;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  const save = () =>
    act('save', () => api.saveMyEmergencyCard(group.groupId, { conditions: linesToItems(conditions), allergies: linesToItems(allergies), medications: linesToItems(medications), notes: notes.trim(), lockScreen, viewers }), 'Saved.');

  async function open(id: string) {
    error = '';
    try {
      opened = await api.emergencyCardOf(group.groupId, id);
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not open.';
    }
  }
</script>

<Card title="Emergency card">
  <div class="stack">
    <p class="quiet">Only what you choose to write. Only the people you pick below can read it, and you can see each time they do. It is kept sealed on the server.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}
    <label class="f">Conditions, one per line
      <textarea rows="3" bind:value={conditions}></textarea>
    </label>
    <label class="f">Allergies, one per line
      <textarea rows="3" bind:value={allergies}></textarea>
    </label>
    <label class="f">Medications, one per line
      <textarea rows="3" bind:value={medications}></textarea>
    </label>
    <label class="f">Anything else a helper should know
      <textarea rows="3" maxlength="500" bind:value={notes}></textarea>
    </label>
    <label class="check"><input type="checkbox" bind:checked={lockScreen} /> Let my phone show this card on its lock screen, where it can</label>
    <fieldset>
      <legend>Who may read it</legend>
      {#each others as m (m.membershipId)}
        <label class="check"><input type="checkbox" checked={viewers.includes(m.membershipId)} onchange={(e) => (viewers = e.currentTarget.checked ? [...viewers, m.membershipId] : viewers.filter((x) => x !== m.membershipId))} /> {m.displayName}</label>
      {:else}
        <p class="quiet">Nobody else is in this group yet.</p>
      {/each}
    </fieldset>
    <div class="acts">
      <Button busy={busy === 'save'} onclick={() => void save()}>Save my card</Button>
      {#if card?.exists}<Button variant="danger" busy={busy === 'rm'} onclick={() => void act('rm', () => api.removeMyEmergencyCard(group.groupId), 'Removed. Its list and log are gone too.')}>Remove my card</Button>{/if}
    </div>
    {#if card && (card.views ?? []).length > 0}
      <h3>Who has read it</h3>
      <ul class="plain">{#each card.views ?? [] as v, i (i)}<li>{viewLine(v)}</li>{/each}</ul>
    {/if}
    {#if shared.length > 0}
      <h3>Cards shared with me</h3>
      <div class="acts">
        {#each shared as p (p.membershipId)}<Button variant="secondary" onclick={() => void open(p.membershipId)}>Open {p.name}'s card</Button>{/each}
      </div>
      <p class="quiet">Opening a card tells its owner.</p>
    {/if}
    {#if opened}
      <section aria-label={`${opened.name}'s emergency card`} class="opened">
        <h3>{opened.name}</h3>
        {#each [['Conditions', opened.conditions], ['Allergies', opened.allergies], ['Medications', opened.medications]] as [label, items] (label)}
          <p><strong>{label}:</strong> {(items as string[]).length > 0 ? (items as string[]).join(', ') : 'None listed'}</p>
        {/each}
        {#if opened.notes}<p>{opened.notes}</p>{/if}
      </section>
    {/if}
  </div>
</Card>

<style>
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f textarea { min-width: 0; font: inherit; }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; align-items: end; }
  .opened { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s3); }
</style>
