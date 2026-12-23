<script lang="ts">
  // One camera on Home, asked for on demand. Nothing loads until the person taps: the picture is
  // read when asked, shown with the time it was taken and the words "not live video", and dropped
  // when the tile goes away. If the person may no longer see the camera, the tile says so and
  // shows nothing. Refreshing on its own happens only when the tile's settings ask for it, never
  // faster than every 30 seconds, and only while the tile is on screen and the page is in view.
  import { onDestroy, onMount, untrack } from 'svelte';
  import { ApiError, type Api, type Camera } from '../../api/client';
  import { takenAt } from '../../cameras/plan';

  let { api, groupId, camera, empty, denied, every = '', refresh = 0 }: { api: Api; groupId: string; camera: string; empty: string; denied: string; every?: string; refresh?: number } = $props();

  let info = $state<Camera | null>(null);
  let phase = $state<'loading' | 'ok' | 'gone'>('loading');
  let pic = $state<{ url: string; at: Date } | null>(null);
  let busy = $state(false);
  let note = $state('');

  function drop() {
    if (pic) URL.revokeObjectURL(pic.url);
    pic = null;
  }
  onDestroy(drop);

  async function load() {
    if (!camera) return;
    try {
      info = (await api.cameras(groupId)).cameras.find((c) => c.id === camera && c.canView) ?? null;
      phase = info ? 'ok' : 'gone';
      if (!info) drop();
    } catch {
      info = null;
      phase = 'gone';
      drop();
    }
  }
  onMount(() => void load());
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  // Optional refresh: off unless the settings chose an interval.
  const seconds = $derived(Math.max(30, Number(every) || 0) * (Number(every) > 0 ? 1 : 0));
  let box: HTMLElement | undefined = $state();
  let inView = $state(false);
  let pageVisible = $state(typeof document === 'undefined' || document.visibilityState === 'visible');
  onMount(() => {
    const seen = () => (pageVisible = document.visibilityState === 'visible');
    document.addEventListener('visibilitychange', seen);
    return () => document.removeEventListener('visibilitychange', seen);
  });
  $effect(() => {
    if (!box || typeof IntersectionObserver === 'undefined') {
      inView = !!box;
      return;
    }
    const io = new IntersectionObserver((entries) => (inView = entries.some((e) => e.isIntersecting)));
    io.observe(box);
    return () => io.disconnect();
  });
  $effect(() => {
    if (seconds <= 0 || phase !== 'ok' || !inView || !pageVisible) return;
    untrack(() => {
      if (!pic || Date.now() - pic.at.getTime() >= seconds * 1000) void show();
    });
    const t = setInterval(() => void show(), seconds * 1000);
    return () => clearInterval(t);
  });

  async function show() {
    if (busy) return;
    busy = true;
    note = '';
    try {
      const blob = await api.cameraSnapshot(groupId, camera);
      drop();
      pic = { url: URL.createObjectURL(blob), at: new Date() };
    } catch (e) {
      drop();
      if (e instanceof ApiError && e.status === 404) {
        phase = 'gone';
      } else {
        note = e instanceof ApiError && e.status === 429 ? 'Wait a moment, then ask again.' : 'The camera could not be reached.';
      }
    } finally {
      busy = false;
    }
  }
</script>

{#if !camera}
  <p class="quiet">{empty}</p>
{:else if phase === 'loading'}
  <p class="quiet">Loading</p>
{:else if phase === 'gone' || !info}
  <p class="quiet">{denied}</p>
{:else}
  <div class="cam" bind:this={box}>
    {#if pic}
      <img src={pic.url} alt="Picture from {info.name}" />
      <p class="quiet">{info.name}. Snapshot at {takenAt(pic.at)}, not live video.</p>
    {:else}
      <strong>{info.name}</strong>
    {/if}
    {#if note}<p class="quiet" role="status">{note}</p>{/if}
    <button type="button" disabled={busy} aria-busy={busy} onclick={() => void show()}>{pic ? 'Refresh picture' : 'Show picture'}</button>
  </div>
{/if}

<style>
  .cam { display: grid; gap: var(--s1); min-width: 0; }
  .quiet { margin: 0; color: var(--c-muted); font-size: var(--font-hint); overflow-wrap: anywhere; }
  img { display: block; width: 100%; max-height: 10rem; object-fit: contain; border-radius: var(--r-field); background: var(--c-line); }
  button {
    font: inherit;
    min-height: var(--control-min);
    border: 2px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
    cursor: pointer;
  }
</style>
