<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError, type Me } from './api/client';
  import { clear, deviceName, load, save } from './lib/session';
  import { appName } from './app';
  import Setup from './screens/Setup.svelte';
  import Login from './screens/Login.svelte';
  import SignedIn from './screens/SignedIn.svelte';

  type View =
    | { kind: 'loading' }
    | { kind: 'unreachable'; message: string }
    | { kind: 'setup-off' }
    | { kind: 'setup' }
    | { kind: 'login' }
    | { kind: 'signed-in'; me: Me };

  let view = $state<View>({ kind: 'loading' });
  let token = $state<string | null>(null);

  const api = new Api(undefined, () => token);
  const device = deviceName(navigator.userAgent);

  async function start() {
    view = { kind: 'loading' };
    const stored = load(localStorage);
    if (stored) {
      token = stored.token;
      try {
        view = { kind: 'signed-in', me: await api.me() };
        return;
      } catch (e) {
        if (e instanceof ApiError && e.status === 0) {
          view = { kind: 'unreachable', message: e.message };
          return;
        }
        clear(localStorage);
        token = null;
      }
    }
    try {
      const s = await api.setupStatus();
      view = s.needsSetup ? (s.setupEnabled ? { kind: 'setup' } : { kind: 'setup-off' }) : { kind: 'login' };
    } catch (e) {
      view = { kind: 'unreachable', message: e instanceof Error ? e.message : 'Cannot reach the server.' };
    }
  }

  async function signedIn(r: { token: string; deviceId: string; accountId: string }) {
    save(localStorage, r);
    token = r.token;
    view = { kind: 'signed-in', me: await api.me() };
  }

  async function signOut() {
    try {
      await api.logout();
    } catch {
      /* the session may already be gone */
    }
    clear(localStorage);
    token = null;
    await start();
  }

  onMount(start);
</script>

<main>
  <header>
    <h1>{appName}</h1>
  </header>

  {#if view.kind === 'loading'}
    <p class="quiet" role="status">Loading</p>
  {:else if view.kind === 'unreachable'}
    <section class="card" role="alert">
      <h2>Cannot reach the server</h2>
      <p>{view.message}</p>
      <button type="button" onclick={start}>Try again</button>
    </section>
  {:else if view.kind === 'setup-off'}
    <section class="card">
      <h2>Setup is turned off</h2>
      <p>
        This server has not been set up yet, and it has no setup password. Whoever runs the server sets
        <code>FAMLOGIC_SETUP_PASSWORD</code> (at least 12 characters) and restarts it. Then this page asks for it.
      </p>
      <button type="button" onclick={start}>Check again</button>
    </section>
  {:else if view.kind === 'setup'}
    <Setup {api} {device} onDone={signedIn} />
  {:else if view.kind === 'login'}
    <Login {api} {device} onDone={signedIn} />
  {:else}
    <SignedIn {api} me={view.me} onSignOut={signOut} />
  {/if}
</main>

<style>
  :global(:root) {
    --ink: #1f2430;
    --quiet: #5b6472;
    --paper: #f6f4ef;
    --card: #ffffff;
    --line: #d9d4c7;
    --accent: #2d6a4f;
    --accent-ink: #ffffff;
    --danger: #a4262c;
  }
  :global(body) {
    margin: 0;
    background: var(--paper);
    color: var(--ink);
    font-family: system-ui, -apple-system, 'Segoe UI', sans-serif;
    line-height: 1.45;
  }
  main {
    max-width: 28rem;
    margin: 0 auto;
    padding: 1.5rem 1rem 3rem;
  }
  header h1 {
    font-family: Georgia, 'Times New Roman', serif;
    font-size: 2rem;
    margin: 0 0 1.25rem;
  }
  :global(.quiet) {
    color: var(--quiet);
  }
  :global(.card) {
    background: var(--card);
    border: 1px solid var(--line);
    border-radius: 0.9rem;
    padding: 1.25rem;
  }
  :global(h2) {
    margin: 0 0 0.75rem;
    font-size: 1.2rem;
  }
  :global(code) {
    background: #efece3;
    padding: 0.1rem 0.3rem;
    border-radius: 0.3rem;
  }
  :global(button) {
    font: inherit;
    padding: 0.6rem 1rem;
    border-radius: 0.6rem;
    border: 1px solid var(--accent);
    background: var(--accent);
    color: var(--accent-ink);
    cursor: pointer;
  }
  :global(button:disabled) {
    opacity: 0.6;
    cursor: default;
  }
</style>
