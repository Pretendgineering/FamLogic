<script lang="ts">
  // Shared pet care: one tap to say the dog is fed, with a warning if someone just did.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type Member, type PetCareEntry, type Profile } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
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

<style>
  .care { border-top: 1px solid var(--c-line); padding: var(--s3) 0; }
  h4 { margin: 0 0 var(--s2); font-size: var(--font-body); }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .btns { margin-top: var(--s2); display: flex; flex-wrap: wrap; gap: var(--s2); }
  .act { display: flex; gap: var(--s2); margin-top: var(--s2); }
  .last, .hist { list-style: none; margin: var(--s2) 0 0; padding: 0; color: var(--c-muted); font-size: var(--font-hint); display: grid; gap: var(--s1); }
  summary { min-height: var(--control-min); display: flex; align-items: center; cursor: pointer; }
</style>
