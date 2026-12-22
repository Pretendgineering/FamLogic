<script lang="ts">
  // Shared pet care: one tap to say the dog is fed, with a warning if someone just did.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type Calendar, type Contact, type Member, type PetCareEntry, type Profile } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';
  import { careKinds, updatedAgo } from './kinds';

  let { api, groupId, pet, members, refresh = 0 }: { api: Api; groupId: string; pet: Profile; members: Member[]; refresh?: number } = $props();

  let entries = $state<PetCareEntry[]>([]);
  let error = $state('');
  let warn = $state<{ kind: (typeof careKinds)[number]; recent: PetCareEntry } | null>(null);
  let busy = $state(false);

  const who = $derived(new Map(members.map((m) => [m.membershipId, m.displayName])));
  const name = (id: string) => who.get(id) ?? 'someone';
  const last = (kind: string) => entries.find((e) => e.kind === kind);

  async function load() {
    try {
      entries = (await api.petCare(groupId, pet.id)).entries;
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Could not load the care log.';
    }
  }
  onMount(load);
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  // A vet visit: what happened, which contact is the vet, and, if the person wants it,
  // one calendar entry for the next appointment. The preview line says exactly what will be made.
  let visiting = $state(false);
  let vNote = $state('');
  let vContact = $state('');
  let vNext = $state(false);
  let vDate = $state('');
  let vTime = $state('');
  let vCalendar = $state('');
  let vRemind = $state(1440);
  let contacts = $state<Contact[]>([]);
  let calendars = $state<Calendar[]>([]);
  async function openVisit() {
    error = '';
    try {
      contacts = (await api.contacts(groupId)).contacts;
    } catch {
      contacts = [];
    }
    try {
      calendars = (await api.calendars(groupId)).calendars.filter((c) => !c.readOnly);
    } catch {
      calendars = [];
    }
    vNote = '';
    vContact = '';
    vNext = false;
    vDate = '';
    vTime = '';
    vCalendar = calendars[0]?.id ?? '';
    visiting = true;
  }
  const visitPreview = $derived(
    vNext && vDate && vCalendar
      ? `One entry will be added to ${calendars.find((c) => c.id === vCalendar)?.name ?? 'the calendar'} on ${vDate}${vTime ? ` at ${vTime}` : ''}${vRemind ? ', with a reminder' : ''}. Nothing is added to a budget.`
      : 'Nothing is added to a calendar or a budget.',
  );
  async function recordVisit() {
    busy = true;
    error = '';
    try {
      await api.recordVetVisit(groupId, pet.id, {
        note: vNote.trim() || undefined,
        contact: vContact || undefined,
        next: vNext ? { date: vDate, time: vTime || undefined, zone: Intl.DateTimeFormat().resolvedOptions().timeZone, calendar: vCalendar, remindMinutes: vRemind } : undefined,
        changeId: newChangeId(),
      });
      visiting = false;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not record the visit.';
    } finally {
      busy = false;
    }
  }

  async function log(kind: (typeof careKinds)[number], confirm = false) {
    busy = true;
    error = '';
    try {
      await api.logPetCare(groupId, pet.id, { kind: kind.id, confirm: confirm || undefined, changeId: newChangeId() });
      warn = null;
      await load();
    } catch (e) {
      const recent = e instanceof ApiError && e.status === 409 ? (e.body as { recent?: PetCareEntry } | undefined)?.recent : undefined;
      if (recent) warn = { kind, recent };
      else error = e instanceof ApiError ? e.message : 'Could not log that.';
    } finally {
      busy = false;
    }
  }
  const now = new Date();
  const lines = $derived(
    careKinds.flatMap((k) => {
      const e = last(k.id);
      return e ? [`${k.done} ${updatedAgo(e.at, now)} by ${name(e.by)}${e.note ? ` (${e.note})` : ''}`] : [];
    }),
  );
</script>

<section class="care">
  <h4>Care</h4>
  {#if pet.memorial}
    <p class="hint">This is a memorial profile. Care has stopped and the history is kept.</p>
  {:else}
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if warn}
      <Banner kind="info">
        {name(warn.recent.by)} logged "{warn.kind.label.toLowerCase()}" {updatedAgo(warn.recent.at, now)}.
        <span class="act"><Button onclick={() => void log(warn!.kind, true)}>Log it again</Button> <Button variant="secondary" onclick={() => (warn = null)}>Cancel</Button></span>
      </Banner>
    {/if}
    <div class="btns">
      {#each careKinds as k (k.id)}
        <Button variant="secondary" {busy} onclick={() => void log(k)}>{k.label}</Button>
      {/each}
      <Button variant="secondary" {busy} onclick={() => void openVisit()}>Vet visit</Button>
    </div>
  {/if}
  <ul class="last">
    {#each lines as l (l)}<li>{l}</li>{/each}
  </ul>
  {#if entries.length > 0}
    <details>
      <summary>Care log</summary>
      <ul class="hist">
        {#each entries as e (e.id)}<li>{new Date(e.at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })} · {e.kind} · {name(e.by)}{e.note ? ` · ${e.note}` : ''}</li>{/each}
      </ul>
    </details>
  {/if}
</section>

{#if visiting}
  <Dialog open title="Record a vet visit" onclose={() => (visiting = false)}>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <label class="f" for="vv-note">What happened</label>
    <textarea id="vv-note" rows="3" maxlength="400" bind:value={vNote}></textarea>
    {#if contacts.length > 0}
      <label class="f" for="vv-vet">Which vet</label>
      <select id="vv-vet" bind:value={vContact}>
        <option value="">Not saying</option>
        {#each contacts as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
      </select>
    {/if}
    {#if calendars.length > 0}
      <label class="check"><input type="checkbox" bind:checked={vNext} /> Put the next appointment on the calendar</label>
    {/if}
    {#if vNext}
      <Field label="Date" type="date" bind:value={vDate} />
      <Field label="Time, if you know it" type="time" bind:value={vTime} />
      <label class="f" for="vv-cal">Calendar</label>
      <select id="vv-cal" bind:value={vCalendar}>{#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select>
      <label class="f" for="vv-rem">Remind me</label>
      <select id="vv-rem" bind:value={vRemind}>
        <option value={0}>No reminder</option>
        <option value={60}>An hour before</option>
        <option value={1440}>A day before</option>
        <option value={10080}>A week before</option>
      </select>
    {/if}
    <p class="hint">{visitPreview}</p>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (visiting = false)}>Cancel</Button>
      <Button disabled={busy || (vNext && (!vDate || !vCalendar))} onclick={() => void recordVisit()}>Record the visit</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  .f { display: block; font-weight: 600; margin: var(--s2) 0 var(--s1); }
  .check { display: flex; gap: var(--s2); align-items: center; margin: var(--s2) 0; }
  textarea, select { font: inherit; width: 100%; box-sizing: border-box; padding: var(--s2) var(--s3); border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); }
  .care { border-top: 1px solid var(--c-line); padding: var(--s3) 0; }
  h4 { margin: 0 0 var(--s2); font-size: var(--font-body); }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .btns { margin-top: var(--s2); display: flex; flex-wrap: wrap; gap: var(--s2); }
  .act { display: flex; gap: var(--s2); margin-top: var(--s2); }
  .last, .hist { list-style: none; margin: var(--s2) 0 0; padding: 0; color: var(--c-muted); font-size: var(--font-hint); display: grid; gap: var(--s1); }
  summary { min-height: var(--control-min); display: flex; align-items: center; cursor: pointer; }
</style>
