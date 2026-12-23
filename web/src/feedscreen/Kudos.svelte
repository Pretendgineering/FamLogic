<script lang="ts">
  // Thank someone (S21, IDEA-067). A kudos can be private to two people. Stars on it are credited at
  // once only when the giver may adjust stars; otherwise an adult approves them here. There are no
  // counts and no rankings.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Kudos, type Member } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';

  let { api, group, members, canPost, onposted }: { api: Api; group: GroupMembership; members: Member[]; canPost: boolean; onposted?: () => void } = $props();

  let mine = $state<Kudos[]>([]);
  let waiting = $state<Kudos[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state(false);
  let to = $state('');
  let note = $state('');
  let stars = $state(0);
  let priv = $state(false);
  let changeId = newChangeId();
  let reversing = $state('');
  let reason = $state('');

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));
  const starText = (k: Kudos) => {
    if (k.stars === 0) return '';
    const n = `${k.stars} ${k.stars === 1 ? 'star' : 'stars'}`;
    return { none: '', proposed: `${n} waiting for an adult`, credited: `${n} given`, declined: `${n} not given`, reversed: `${n} given, then corrected` }[k.status];
  };

  async function load() {
    try {
      const [a, w] = await Promise.all([api.kudos(group.groupId), api.kudosWaiting(group.groupId)]);
      mine = a.kudos;
      waiting = w.kudos;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load kudos.';
    }
    loaded = true;
  }
  onMount(load);

  async function give(e: Event) {
    e.preventDefault();
    if (busy || !to || !note.trim()) return;
    busy = true;
    try {
      await api.giveKudos(group.groupId, { toMemberId: to, note: note.trim(), stars, private: priv, changeId });
      to = '';
      note = '';
      stars = 0;
      priv = false;
      changeId = newChangeId();
      await load();
      onposted?.();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not send the thank-you.';
    } finally {
      busy = false;
    }
  }
  async function decide(k: Kudos, verb: 'approve' | 'decline') {
    try {
      await api.decideKudos(group.groupId, k.id, verb);
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : `Could not ${verb} the stars.`;
    }
  }
  async function reverse(k: Kudos) {
    if (!reason.trim()) return;
    try {
      await api.reverseKudos(group.groupId, k.id, reason.trim());
      reversing = '';
      reason = '';
      await load();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Could not correct the stars.';
    }
  }
</script>

<section class="kudos" aria-label="Kudos">
  <h3>Thank someone</h3>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if canPost}
    <form onsubmit={give}>
      <label>To
        <select bind:value={to}>
          <option value="">Choose a person</option>
          {#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
        </select>
      </label>
      <label>What for
        <textarea rows="2" maxlength="500" bind:value={note}></textarea>
      </label>
      <label>Stars
        <select bind:value={stars}>{#each [0, 1, 2, 3, 5, 10] as n (n)}<option value={n}>{n}</option>{/each}</select>
      </label>
      <label class="check"><input type="checkbox" bind:checked={priv} /> Only {to ? nameOf(to) : 'they'} and I can see this</label>
      <p class="quiet">{priv ? 'This will not appear in the Family Feed.' : 'This will appear in the Family Feed.'} Stars you give are credited once an adult who may give stars has approved them.</p>
      <Button type="submit" disabled={busy || !to || !note.trim()}>Send thank-you</Button>
    </form>
  {/if}
  {#if !loaded}
    <p class="quiet">Loading</p>
  {:else}
    {#if waiting.length > 0}
      <h4>Stars waiting for approval</h4>
      <ul>
        {#each waiting as k (k.id)}
          <li>
            <p class="body">{nameOf(k.fromMemberId)} to {nameOf(k.toMemberId)}: {k.stars} {k.stars === 1 ? 'star' : 'stars'}{k.note ? `. ${k.note}` : ''}</p>
            <div class="row">
              <Button onclick={() => decide(k, 'approve')}>Give the stars</Button>
              <Button variant="secondary" onclick={() => decide(k, 'decline')}>Do not give</Button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
    <h4>My thank-yous</h4>
    {#if mine.length === 0}
      <p class="quiet">No thank-yous yet</p>
    {:else}
      <ul>
        {#each mine as k (k.id)}
          <li>
            <p class="body">{nameOf(k.fromMemberId)} to {nameOf(k.toMemberId)}: {k.note}</p>
            <p class="quiet">{k.private ? 'Private. ' : ''}{starText(k)}</p>
            {#if k.canDecide && k.status === 'credited'}
              {#if reversing === k.id}
                <label>Why correct these stars
                  <input type="text" maxlength="200" bind:value={reason} />
                </label>
                <div class="row">
                  <Button onclick={() => reverse(k)} disabled={!reason.trim()}>Take the stars back</Button>
                  <Button variant="secondary" onclick={() => { reversing = ''; reason = ''; }}>Cancel</Button>
                </div>
              {:else}
                <button class="link" type="button" onclick={() => (reversing = k.id)}>Correct the stars</button>
              {/if}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

<style>
  .kudos { display: grid; gap: var(--s2); padding: var(--s2); border: 1px solid var(--c-line); border-radius: var(--r-field); }
  h3, h4 { margin: 0; }
  h4 { font-size: var(--font-hint); color: var(--c-muted); }
  form { display: grid; gap: var(--s2); }
  label { display: grid; gap: var(--s1); }
  select, input[type='text'], textarea { font: inherit; width: 100%; box-sizing: border-box; min-height: var(--control-min); border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: var(--s1) var(--s2); }
  .check { display: flex; gap: var(--s1); align-items: center; font-weight: 400; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); padding: var(--s2); border: 1px solid var(--c-line); border-radius: var(--r-field); }
  .body { margin: 0; overflow-wrap: anywhere; }
  .quiet { color: var(--c-muted); margin: 0; }
  .link { justify-self: start; background: none; border: 0; padding: 0; color: var(--c-accent); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
