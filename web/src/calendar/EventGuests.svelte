<script lang="ts">
  // Guests without an account: one private link each, for a party or a visit.
  // The organiser chooses what the page shows and sees what each guest said.
  import { onMount } from 'svelte';
  import { Api, ApiError, type DietaryTag, type GuestLink } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import { guestUrl } from '../lib/guest';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, groupId, eventId, onclose }: { api: Api; groupId: string; eventId: string; onclose: () => void } = $props();

  let links = $state<GuestLink[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let label = $state('');
  let days = $state(30);
  let showPlace = $state(false);
  let showNotes = $state(false);
  let extraMax = $state(0);
  let ask = $state('');
  let fresh = $state<{ label: string; url: string } | null>(null);
  let copied = $state(false);
  // A guest's answer can become a temporary food note that ends with the event.
  let noting = $state<string | null>(null);
  let noted = $state<Record<string, boolean>>({});
  let foodKind = $state<DietaryTag['kind']>('allergy');
  let foodLabel = $state('');
  let foodLevel = $state<DietaryTag['level']>('required');

  const answers: Record<string, string> = { attending: 'Coming', maybe: 'Maybe', not_attending: 'Not coming', '': 'No answer yet' };

  async function load() {
    try {
      links = (await api.guestLinks(groupId, eventId)).links;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load the guest links.';
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function make(e?: Event) {
    e?.preventDefault();
    if (!label.trim()) return;
    busy = true;
    error = '';
    copied = false;
    try {
      const r = await api.createGuestLink(groupId, eventId, { label: label.trim(), days, showNotes, showPlace, extraMax, ask: ask.trim() || undefined });
      fresh = { label: r.link.label, url: guestUrl(r.path, window.location.origin) };
      label = '';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not make the link.';
    } finally {
      busy = false;
    }
  }
  async function noteFood(l: GuestLink) {
    busy = true;
    try {
      await api.addDietaryTag(groupId, { person: '', event: eventId, guest: l.label, kind: foodKind, label: foodLabel.trim(), level: foodLevel, changeId: newChangeId() });
      noted[l.id] = true;
      noting = null;
      foodLabel = '';
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save the food note.';
    } finally {
      busy = false;
    }
  }

  async function stop(id: string) {
    error = '';
    try {
      await api.revokeGuestLink(groupId, eventId, id);
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not stop the link.';
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(fresh!.url);
      copied = true;
    } catch {
      copied = false;
    }
  }
</script>

<Dialog open={true} title="Guests without an account" {onclose}>
  {#snippet children()}
    <p class="quiet">Make a private link for each guest. They see the title and time, and only what you tick below. They never see who else is coming, or anything else in FamLogic. Stop a link here at any time.</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if fresh}
      <div class="fresh" role="status">
        <p><strong>{fresh.label}</strong>: send them this link now. It is not shown again.</p>
        <input readonly value={fresh.url} aria-label="Guest link" onfocus={(e) => e.currentTarget.select()} />
        <Button variant="secondary" onclick={copy}>{copied ? 'Copied' : 'Copy link'}</Button>
      </div>
    {/if}
    <form onsubmit={make}>
      <Field label="Who is it for (only you see this)" bind:value={label} required />
      <label class="f">The link works for
        <select bind:value={days}>
          <option value={7}>7 days</option>
          <option value={30}>30 days</option>
          <option value={90}>90 days</option>
          <option value={365}>A year</option>
        </select>
      </label>
      <label class="check"><input type="checkbox" bind:checked={showPlace} /> Show the place</label>
      <label class="check"><input type="checkbox" bind:checked={showNotes} /> Show the notes</label>
      <label class="f">Extra people they may bring
        <select bind:value={extraMax}>
          {#each Array.from({ length: 11 }, (_, i) => i) as n}<option value={n}>{n}</option>{/each}
        </select>
      </label>
      <Field label="A question to ask, such as dietary needs (optional)" bind:value={ask} />
      <Button onclick={() => make()} {busy}>Make a link</Button>
    </form>
    {#if loading}
      <Skeleton lines={2} />
    {:else if links.length > 0}
      <ul>
        {#each links as l (l.id)}
          <li>
            <span>
              <strong>{l.label}</strong>
              <span class="quiet">{answers[l.response] ?? l.response}{l.extra > 0 ? `, plus ${l.extra}` : ''}{l.expired ? ', expired' : ''}</span>
              {#if l.answer}<br /><span class="quiet">{l.answer}</span>{/if}
            </span>
            {#if l.answer && noting !== l.id}
              <Button variant="secondary" onclick={() => { noting = l.id; foodLabel = ''; }}>{noted[l.id] ? 'Note another' : 'Note a food need'}</Button>
            {/if}
            <Button variant="danger" onclick={() => stop(l.id)}>Stop</Button>
          </li>
          {#if noting === l.id}
            <li class="note">
              <p class="quiet">A food note for {l.label}, only until this event ends. Meal planning uses it; it is not shown on any screen.</p>
              <label class="f">Kind
                <select bind:value={foodKind}>
                  <option value="allergy">Allergy</option>
                  <option value="intolerance">Intolerance</option>
                  <option value="religious">Religious</option>
                  <option value="ethical">Ethical</option>
                  <option value="dislike">Dislike</option>
                  <option value="custom">Other</option>
                </select>
              </label>
              <Field label="What to avoid" bind:value={foodLabel} />
              <label class="f">How strict
                <select bind:value={foodLevel}>
                  <option value="required">Must avoid</option>
                  <option value="strong">Strongly prefer to avoid</option>
                  <option value="ordinary">Prefer to avoid</option>
                </select>
              </label>
              <Button disabled={busy || !foodLabel.trim()} onclick={() => noteFood(l)}>Save the note</Button>
              <Button variant="secondary" onclick={() => (noting = null)}>Cancel</Button>
            </li>
          {/if}
        {/each}
      </ul>
    {/if}
  {/snippet}
  {#snippet actions()}
    <Button variant="secondary" onclick={onclose}>Close</Button>
  {/snippet}
</Dialog>

<style>
  .note { display: flex; flex-direction: column; gap: var(--s2); }
  form {
    display: flex;
    flex-direction: column;
    gap: var(--s3);
    margin: var(--s3) 0;
  }
  .f {
    display: flex;
    flex-direction: column;
    gap: var(--s1);
  }
  .check {
    display: flex;
    align-items: center;
    gap: var(--s2);
    min-height: var(--control-min);
  }
  input[readonly],
  select {
    font: inherit;
    min-height: var(--control-min);
    padding: var(--s2) var(--s3);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
  }
  .fresh {
    display: flex;
    flex-direction: column;
    gap: var(--s2);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    padding: var(--s3);
    margin: var(--s3) 0;
  }
  .fresh p {
    margin: 0;
  }
  ul {
    list-style: none;
    padding: 0;
    margin: var(--s3) 0 0;
    display: grid;
    gap: var(--s2);
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s2) var(--s3);
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
</style>
