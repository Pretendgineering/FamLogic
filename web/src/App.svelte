<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError, type Me } from './api/client';
  import { clear, deviceName, load, save } from './lib/session';
  import { appName } from './app';
  import Setup from './screens/Setup.svelte';
  import RecoveryKit from './screens/RecoveryKit.svelte';
  import Login from './screens/Login.svelte';
  import SignedIn from './screens/SignedIn.svelte';
  import Join from './screens/Join.svelte';
  import { parseJoinToken } from './lib/join';
  import { parseGuestToken } from './lib/guest';
  import { isScreenRoute } from './lib/screen';
  import ScreenApp from './displays/ScreenApp.svelte';
  import Guest from './screens/Guest.svelte';
  import { parseCareSecret } from './lib/care';
  import CareCardPage from './screens/CareCardPage.svelte';
  import Appearance from './screens/Appearance.svelte';
  import Card from './ui/Card.svelte';
  import Button from './ui/Button.svelte';
  import Banner from './ui/Banner.svelte';
  import Skeleton from './ui/Skeleton.svelte';

  type View =
    | { kind: 'loading' }
    | { kind: 'unreachable'; message: string }
    | { kind: 'setup-off' }
    | { kind: 'setup' }
    | { kind: 'kit'; groupId: string }
    | { kind: 'login' }
    | { kind: 'signed-in'; me: Me };

  let view = $state<View>({ kind: 'loading' });
  // A demo server says so on every screen (spec 12.11).
  let demo = $state(false);
  let token = $state<string | null>(null);
  // An invitation link in the address takes over until it is used or set aside.
  // A Care Card link needs no account and shows only that card.
  const careSecret = parseCareSecret(location.hash);
  let joinToken = $state<string | null>(parseJoinToken(location.hash));

  // A guest link is a page of its own: it asks the server nothing but that page.
  const guestToken = parseGuestToken(location.hash);
  // A shared screen is a page of its own, with its own token and no account.
  const isScreen = isScreenRoute(location.hash);
  const guestApi = new Api(undefined, () => null);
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
      view = { kind: 'unreachable', message: e instanceof Error ? e.message : 'Cannot reach the server. Check the connection and try again.' };
    }
  }

  async function signedIn(r: { token: string; deviceId: string; accountId: string }) {
    save(localStorage, r);
    token = r.token;
    view = { kind: 'signed-in', me: await api.me() };
  }

  // First-run setup ends with the recovery kit: the person is held here until
  // the saved file has been checked (spec 05C, OPEN-07).
  async function setUp(r: { token: string; deviceId: string; accountId: string; groupId: string }) {
    save(localStorage, r);
    token = r.token;
    view = { kind: 'kit', groupId: r.groupId };
  }

  async function kitSaved() {
    view = { kind: 'signed-in', me: await api.me() };
  }

  function leaveJoin() {
    joinToken = null;
    history.replaceState(null, '', location.pathname + location.search);
  }

  // After joining, the groups list is loaded afresh by SignedIn.
  async function joined(r: { token: string; deviceId: string; accountId: string } | null) {
    if (r) await signedIn(r);
    leaveJoin();
    if (!r) await start();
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

  onMount(() => {
    if (!guestToken && !careSecret && !isScreen) {
      void start();
      api.setupStatus().then((s) => (demo = s.demo === true)).catch(() => {});
    }
  });
</script>

{#if isScreen}
  <ScreenApp />
{:else if guestToken}
  <main>
    <Guest api={guestApi} secret={guestToken} />
  </main>
{:else}
<main class={view.kind === 'signed-in' && !joinToken && !careSecret ? 'wide' : undefined}>
  <header>
    <h1>{appName}</h1>
    {#if view.kind !== 'signed-in'}<Appearance />{/if}
  </header>

  {#if demo}
    <Banner kind="info">
      {#if view.kind === 'login'}
        This is a demo: a made-up family on a throwaway server. It starts fresh whenever the server restarts and sends nothing to anyone. Sign in as Jules (an adult), Sam (a teenager), Robin (a young child) or Pat (a grandparent) with the password <code>demo-password-cedar</code>.
      {:else}
        Demo: a made-up family. It starts fresh when the server restarts and sends nothing to anyone.
      {/if}
    </Banner>
  {/if}

  {#if careSecret}
    <CareCardPage {api} secret={careSecret} />
  {:else if view.kind === 'loading'}
    <Skeleton lines={3} />
  {:else if view.kind === 'unreachable'}
    <Card title="Cannot reach the server">
      <Banner kind="error">{view.message}</Banner>
      <p><Button onclick={start}>Try again</Button></p>
    </Card>
  {:else if joinToken && (view.kind === 'login' || view.kind === 'signed-in')}
    {#key joinToken}
      <Join {api} {device} token={joinToken} signedInAs={view.kind === 'signed-in' ? view.me.username : null} onJoined={joined} onSkip={leaveJoin} />
    {/key}
  {:else if view.kind === 'setup-off'}
    <Card title="Setup is turned off">
      <p>
        This server has not been set up yet, and it has no setup password. Whoever runs the server sets
        <code>FAMLOGIC_SETUP_PASSWORD</code> (at least 12 characters) and restarts it. Then this page asks for it.
      </p>
      <Button onclick={start}>Check again</Button>
    </Card>
  {:else if view.kind === 'setup'}
    <Setup {api} {device} onDone={setUp} />
  {:else if view.kind === 'kit'}
    <RecoveryKit {api} groupId={view.groupId} onDone={kitSaved} />
  {:else if view.kind === 'login'}
    <Login {api} {device} onDone={signedIn} />
  {:else}
    <SignedIn {api} me={view.me} onSignOut={signOut} />
  {/if}
</main>
{/if}

<style>
  main {
    max-width: 28rem;
    margin: 0 auto;
    padding: var(--s5) var(--s4) 3rem;
  }
  @media (max-width: 720px) {
    main {
      padding-bottom: 6rem; /* room for the bottom bar */
    }
  }
  /* Signed in, the page uses a tablet's or a desktop's width, as Android does; setup and sign-in stay narrow. */
  @media (min-width: 600px) {
    main.wide {
      max-width: 56rem;
    }
  }
  @media (min-width: 960px) {
    main {
      max-width: 40rem;
    }
    main.wide {
      max-width: 72rem;
    }
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: var(--s3);
    margin-bottom: var(--s5);
  }
  header h1 {
    font-size: var(--font-title);
    margin: 0;
  }
  code {
    background: var(--c-surface-2);
    padding: 0 var(--s1);
    border-radius: var(--r-badge);
  }
</style>
