<script lang="ts">
  // Send a short message to the shared screens, or start quiet time on them, from a phone or a browser.
  // It lasts a few minutes and can be ended early. A screen shows only the words, never who sent them.
  import { onMount } from 'svelte';
  import { ApiError, type Api, type DisplayNotice, type GroupMembership, type SharedScreen } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';

  let { api, group, screens }: { api: Api; group: GroupMembership; screens: SharedScreen[] } = $props();

  let text = $state('');
  let minutes = $state(10);
  let target = $state('');
  let active = $state<DisplayNotice[]>([]);
  let error = $state('');
  let busy = $state('');

  const nameOf = (id: string) => screens.find((s) => s.id === id)?.name ?? 'a screen';
  const toWords = (n: DisplayNotice) => (n.displayIds.length === 0 ? 'every screen' : n.displayIds.map(nameOf).join(', '));
  const until = (n: DisplayNotice) => new Date(n.endsAt).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });

  async function load() {
    try {
      active = (await api.displayNotices(group.groupId)).notices;
    } catch {
      active = [];
    }
  }
  onMount(() => void load());

  async function send(kind: 'message' | 'quiet') {
    busy = kind;
    error = '';
    try {
      await api.sendDisplayNotice(group.groupId, { kind, text: kind === 'message' ? text.trim() : undefined, minutes, displayIds: target ? [target] : [] });
      if (kind === 'message') text = '';
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Cannot reach the server. Check the connection and try again.';
    } finally {
      busy = '';
    }
  }

  async function end(n: DisplayNotice) {
    busy = n.id;
    try {
      await api.cancelDisplayNotice(group.groupId, n.id);
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Cannot reach the server. Check the connection and try again.';
    } finally {
      busy = '';
    }
  }
</script>

<section class="notices" aria-label="Send to screens">
  <h2>Send to screens</h2>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  <label class="f">Message
    <input bind:value={text} maxlength="200" placeholder="Dinner in five minutes" />
  </label>
  <div class="pair">
    <label class="f">Which screens
      <select bind:value={target}><option value="">Every screen</option>{#each screens as s (s.id)}<option value={s.id}>{s.name}</option>{/each}</select>
    </label>
    <label class="f">For
      <select bind:value={minutes}>{#each [5, 10, 30, 60, 120] as m (m)}<option value={m}>{m < 60 ? `${m} minutes` : m === 60 ? 'An hour' : 'Two hours'}</option>{/each}</select>
    </label>
  </div>
  <div class="acts">
    <Button busy={busy === 'message'} disabled={text.trim() === ''} onclick={() => send('message')}>Send message</Button>
    <Button variant="secondary" busy={busy === 'quiet'} onclick={() => send('quiet')}>Start quiet time</Button>
  </div>
  <p class="quiet">Quiet time puts the screens on a dim clock. Anyone can still touch a screen to wake it.</p>
  {#if active.length > 0}
    <ul class="list">
      {#each active as n (n.id)}
        <li class="card">
          <div class="title">{n.kind === 'quiet' ? 'Quiet time' : n.text}</div>
          <div class="meta">On {toWords(n)} until {until(n)}{n.sentBy ? `, sent by ${n.sentBy}` : ''}.</div>
          <div class="acts"><Button variant="secondary" busy={busy === n.id} onclick={() => end(n)}>End {n.kind === 'quiet' ? 'quiet time' : 'this message'} now</Button></div>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .notices { display: grid; gap: var(--s3); min-width: 0; }
  h2 { margin: 0; font-size: var(--font-card); }
  .f { display: grid; gap: var(--s1); }
  .pair { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s3); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .card { display: grid; gap: var(--s1); background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-card); box-shadow: var(--shadow); padding: var(--s3); }
  .title { font-weight: 600; overflow-wrap: anywhere; }
  .meta, .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
</style>
