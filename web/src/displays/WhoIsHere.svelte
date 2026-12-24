<script lang="ts">
  // Identifying at a shared screen (spec 04B): pick yourself, enter your PIN, see your own open tasks
  // for a short time, then the screen goes back to its shared view. Nothing about the person stays
  // here once the time is up, and the server is what decides when that is.
  import { onDestroy } from 'svelte';
  import { ApiError } from '../api/client';
  import type { ScreenApi, ScreenIdentity } from './screenApi';
  import { dayText } from '../home/maintenanceDue';
  import PictureKeypad from './PictureKeypad.svelte';

  let { api, onopen, canComplete = false }: { api: ScreenApi; onopen?: (open: boolean) => void; canComplete?: boolean } = $props();

  type Mode = 'closed' | 'people' | 'pin' | 'day';
  let mode = $state<Mode>('closed');
  type Who = { membershipId: string; firstName: string; style?: 'digits' | 'pictures' };
  let people = $state<Who[]>([]);
  let chosen = $state<Who | null>(null);
  const pictures = $derived(chosen?.style === 'pictures');
  let pin = $state('');
  let error = $state('');
  let busy = $state(false);
  let me = $state<ScreenIdentity | null>(null);
  let left = $state(0);
  let lastTouch = 0;
  let tick: ReturnType<typeof setInterval> | undefined;

  function setMode(m: Mode) {
    mode = m;
    onopen?.(m !== 'closed');
  }

  function reset() {
    clearInterval(tick);
    tick = undefined;
    chosen = null;
    pin = '';
    error = '';
    me = null;
    left = 0;
    setMode('closed');
  }

  async function start() {
    error = '';
    try {
      people = (await api.displayPeople()).people;
      setMode('people');
    } catch {
      error = 'Cannot reach the server. Check the connection and try again.';
      setMode('people');
    }
  }

  function pick(p: Who) {
    chosen = p;
    pin = '';
    error = '';
    setMode('pin');
  }

  const press = (d: string) => {
    if (pin.length < 8) pin += d;
  };

  async function submit() {
    if (!chosen || pin.length < 4) return;
    busy = true;
    try {
      me = await api.identifyAtScreen(chosen.membershipId, pin);
      pin = '';
      error = '';
      begin();
    } catch (e) {
      pin = '';
      error = e instanceof ApiError && e.status === 429 ? 'Too many tries. Wait a few minutes.' : e instanceof ApiError && e.status === 401 ? 'That did not work.' : 'Cannot reach the server. Check the connection and try again.';
    } finally {
      busy = false;
    }
  }

  function begin() {
    setMode('day');
    lastTouch = Date.now();
    clearInterval(tick);
    tick = setInterval(async () => {
      if (me?.expiresAt) left = Math.max(0, Math.round((new Date(me.expiresAt).getTime() - Date.now()) / 1000));
      if (left <= 0) return reset();
      // A refresh keeps the tasks current but is not use, so it does not extend the time.
      if (Math.round(Date.now() / 1000) % 10 === 0) {
        try {
          const r = await api.screenIdentity(false);
          if (!r.identified) return reset();
          me = r;
        } catch {
          // keep counting down; the time still runs out
        }
      }
    }, 1000);
    if (me?.expiresAt) left = Math.max(0, Math.round((new Date(me.expiresAt).getTime() - Date.now()) / 1000));
  }

  // Touching the screen counts as using it, at most every few seconds.
  async function touched() {
    if (mode !== 'day' || Date.now() - lastTouch < 3000) return;
    lastTouch = Date.now();
    try {
      const r = await api.screenIdentity(true);
      if (!r.identified) return reset();
      me = r;
      left = Math.max(0, Math.round((new Date(r.expiresAt ?? 0).getTime() - Date.now()) / 1000));
    } catch {
      // the countdown carries on
    }
  }

  async function finish(id: string) {
    busy = true;
    try {
      me = await api.completeScreenTask(id);
      error = '';
      void touched();
    } catch (e) {
      error = e instanceof ApiError && e.status === 409 ? 'That one is waiting on something else.' : e instanceof ApiError && e.status === 401 ? 'Time is up. Enter your PIN again.' : 'Cannot reach the server. Check the connection and try again.';
    } finally {
      busy = false;
    }
  }

  async function leave() {
    try {
      await api.leaveScreen();
    } finally {
      reset();
    }
  }

  onDestroy(() => clearInterval(tick));
</script>

{#if mode === 'closed'}
  <button class="who" type="button" onclick={() => void start()}>Who is here?</button>
{:else}
  <div class="veil" role="dialog" tabindex="-1" aria-modal="true" aria-label="Who is here" onpointerdown={() => void touched()}>
    <div class="panel">
      {#if mode === 'people'}
        <h2>Who is here?</h2>
        {#if error}<p class="err" role="alert">{error}</p>{/if}
        {#if people.length === 0 && !error}<p class="quiet">Nobody has set a PIN yet. Set one under Family Display on your own device.</p>{/if}
        <div class="names">
          {#each people as p (p.membershipId)}
            <button type="button" onclick={() => pick(p)}>{p.firstName}</button>
          {/each}
        </div>
        <button type="button" class="plain" onclick={reset}>Cancel</button>
      {:else if mode === 'pin' && chosen}
        <h2>{chosen.firstName}, {pictures ? 'press your pictures' : 'enter your PIN'}</h2>
        <p class="dots" aria-live="polite" aria-label="{pin.length} {pictures ? 'pictures' : 'digits'} entered">{'•'.repeat(pin.length) || ' '}</p>
        {#if error}<p class="err" role="alert">{error}</p>{/if}
        {#if pictures}
          <PictureKeypad size={72} onpress={(d) => { if (pin.length < 6) pin += d; }} />
          <div class="row">
            <button type="button" class="plain" onclick={() => (pin = pin.slice(0, -1))} aria-label="Delete the last picture">Delete</button>
            <button type="button" class="go" disabled={pin.length < 4 || busy} onclick={() => void submit()}>OK</button>
          </div>
        {:else}
        <div class="pad">
          {#each ['1', '2', '3', '4', '5', '6', '7', '8', '9'] as d (d)}
            <button type="button" onclick={() => press(d)}>{d}</button>
          {/each}
          <button type="button" class="plain" onclick={() => (pin = pin.slice(0, -1))} aria-label="Delete the last digit">Delete</button>
          <button type="button" onclick={() => press('0')}>0</button>
          <button type="button" class="go" disabled={pin.length < 4 || busy} onclick={() => void submit()}>OK</button>
        </div>
        {/if}
        <button type="button" class="plain" onclick={reset}>Cancel</button>
      {:else if mode === 'day' && me}
        <h2>{me.firstName}'s tasks</h2>
        {#if me.tasks.length === 0}
          <p class="quiet">Nothing open for you.</p>
        {:else}
          <ul>
            {#each me.tasks as t (t.id)}
              <li><span>{t.title}</span>{#if t.due}<small>{dayText(t.due)}</small>{/if}{#if canComplete}<button type="button" disabled={busy} aria-label={`Mark ${t.title} done`} onclick={() => void finish(t.id)}>Done</button>{/if}</li>
            {/each}
          </ul>
        {/if}
        {#if error}<p role="alert">{error}</p>{/if}
        <p class="quiet" aria-live="off">Back to the shared view in {left} seconds, or touch the screen to stay.</p>
        <button type="button" onclick={() => void leave()}>Done</button>
      {/if}
    </div>
  </div>
{/if}

<style>
  .who { position: absolute; right: var(--s3); left: auto; bottom: var(--who-bottom, var(--s3)); z-index: 5; font: inherit; font-size: 1.4em; min-height: var(--control-min); padding: 0 var(--s3); border-radius: var(--r-field); border: 2px solid var(--c-line); background: var(--c-surface); color: var(--c-text); }
  .veil { position: absolute; inset: 0; z-index: 10; display: grid; place-items: center; background: rgba(0, 0, 0, 0.55); }
  .panel { box-shadow: var(--shadow-lg); background: var(--c-surface); color: var(--c-text); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s4); display: grid; gap: var(--s3); justify-items: center; max-width: 80vw; max-height: 90vh; overflow: auto; font-size: 1.6em; }
  h2 { margin: 0; font-size: 1.4em; text-align: center; }
  .names { display: flex; flex-wrap: wrap; gap: var(--s2); justify-content: center; }
  button { font: inherit; min-height: var(--control-min); min-width: var(--control-min); padding: 0 var(--s3); border-radius: var(--r-field); border: 2px solid var(--c-line); background: var(--c-surface-2); color: var(--c-text); }
  button.plain { background: transparent; }
  button.go { background: var(--c-accent); color: var(--c-on-accent); }
  button:disabled { opacity: 0.5; }
  .pad { display: grid; grid-template-columns: repeat(3, 1fr); gap: var(--s2); }
  .row { display: flex; gap: var(--s2); }
  .dots { margin: 0; min-height: 1.5em; letter-spacing: 0.3em; font-size: 1.4em; }
  .err { margin: 0; color: var(--c-danger); }
  .quiet { margin: 0; color: var(--c-muted); font-size: 0.8em; text-align: center; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 18em; }
  li { display: flex; justify-content: space-between; gap: var(--s3); }
  small { color: var(--c-muted); }
</style>
