<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError, type InvitationPreview, type JoinResponse } from '../api/client';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let {
    api,
    token,
    device,
    signedInAs = null,
    onJoined,
    onSkip,
  }: {
    api: Api;
    token: string;
    device: string;
    /** The username of the account already signed in on this device, if any. */
    signedInAs?: string | null;
    onJoined: (r: { token: string; deviceId: string; accountId: string } | null) => void | Promise<void>;
    onSkip: () => void;
  } = $props();

  let preview = $state<InvitationPreview | null>(null);
  let broken = $state('');
  let existing = $state(false);
  let username = $state('');
  let password = $state('');
  let displayName = $state('');
  let error = $state('');
  let busy = $state(false);

  onMount(async () => {
    try {
      preview = await api.previewInvitation(token);
    } catch (e) {
      broken =
        e instanceof ApiError && e.status === 404
          ? 'This invitation does not work. It may have been used, cancelled or have expired. Ask the person who invited you for a new one.'
          : e instanceof Error
            ? e.message
            : 'Something went wrong.';
    }
  });

  async function create(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const r: JoinResponse = await api.joinWithInvitation({
        token,
        username: username.trim(),
        password,
        displayName: displayName.trim() || undefined,
        deviceName: device,
        deviceKind: 'web',
      });
      await onJoined({ token: r.token, deviceId: r.deviceId, accountId: r.accountId });
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  // Someone who already has an account signs in, then accepts with that account.
  async function signInAndAccept(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const s = await api.login({ username: username.trim(), password, deviceName: device, deviceKind: 'web' });
      // Accept with the new session before the app switches to it.
      await new Api(undefined, () => s.token).acceptInvitation(token, displayName.trim() || username.trim());
      await onJoined({ token: s.token, deviceId: s.deviceId, accountId: s.accountId });
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function accept(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await api.acceptInvitation(token, displayName.trim() || signedInAs || '');
      await onJoined(null);
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
</script>

{#if broken}
  <Card title="Invitation">
    <Banner kind="error">{broken}</Banner>
    <p><Button variant="secondary" onclick={onSkip}>Continue</Button></p>
  </Card>
{:else if !preview}
  <Skeleton lines={3} />
{:else if signedInAs}
  <Card title="Join {preview.groupName}">
    <p>You are invited to join <strong>{preview.groupName}</strong> as {signedInAs}.</p>
    <form onsubmit={accept}>
      <Field label="Your name in this group" bind:value={displayName} />
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      <div class="row">
        <Button type="submit" busy={busy}>Join {preview.groupName}</Button>
        <Button variant="secondary" onclick={onSkip}>Not now</Button>
      </div>
    </form>
  </Card>
{:else if existing}
  <Card title="Sign in to join {preview.groupName}">
    <form onsubmit={signInAndAccept}>
      <Field label="Username" bind:value={username} autocomplete="username" required />
      <Field label="Password" type="password" bind:value={password} autocomplete="current-password" required />
      <Field label="Your name in this group" bind:value={displayName} />
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      <div class="row">
        <Button type="submit" busy={busy}>Sign in and join</Button>
        <Button variant="secondary" onclick={() => (existing = false)}>I need an account</Button>
      </div>
    </form>
  </Card>
{:else}
  <Card title="Join {preview.groupName}">
    <p>You are invited to join <strong>{preview.groupName}</strong>. Choose a username and password to make your account.</p>
    <form onsubmit={create}>
      <Field label="Username" bind:value={username} autocomplete="username" required />
      <Field label="Password (at least 10 characters)" type="password" bind:value={password} autocomplete="new-password" required />
      <Field label="Your name in this group" bind:value={displayName} />
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      <div class="row">
        <Button type="submit" busy={busy}>Create account and join</Button>
        <Button variant="secondary" onclick={() => (existing = true)}>I already have an account</Button>
      </div>
    </form>
  </Card>
{/if}

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  .row {
    display: flex;
    gap: var(--s3);
    flex-wrap: wrap;
  }
</style>
