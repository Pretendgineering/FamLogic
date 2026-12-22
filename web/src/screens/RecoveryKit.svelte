<script lang="ts">
  import { Api, ApiError } from '../api/client';
  import { saveText } from '../lib/download';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, groupId, onDone }: { api: Api; groupId: string; onDone: () => void | Promise<void> } = $props();
  let password = $state('');
  let passphrase = $state('');
  let again = $state('');
  let error = $state('');
  let busy = $state(false);
  let made = $state(false);
  let fileText = $state('');

  const mismatch = $derived(again !== '' && again !== passphrase ? 'The two passphrases are not the same.' : '');

  async function make(e: SubmitEvent) {
    e.preventDefault();
    if (passphrase !== again) return;
    error = '';
    busy = true;
    try {
      await api.elevate(password, groupId);
      const { file } = await api.exportRecoveryKit(passphrase);
      saveText('famlogic-recovery-kit.json', file, 'application/json');
      made = true;
      password = '';
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }

  async function pick(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    fileText = f ? await f.text() : '';
  }

  async function confirm(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      await api.confirmRecoveryKit(fileText, passphrase);
      await onDone();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
</script>

<Card title="Save your recovery kit">
  {#if !made}
    <form onsubmit={make}>
      <p class="quiet">
        The kit holds the keys that open your backups. If this computer is lost, a backup cannot be opened without it. Choose a passphrase
        and write it down; nobody can recover it for you. Keep the file and the passphrase in two different safe places, away from this computer.
      </p>
      <Field label="Kit passphrase (at least 12 characters)" type="password" bind:value={passphrase} autocomplete="new-password" required />
      <Field label="Type the passphrase again" type="password" bind:value={again} autocomplete="new-password" required error={mismatch} />
      <Field label="Your account password, to confirm it is you" type="password" bind:value={password} autocomplete="current-password" required />
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      <Button type="submit" busy={busy}>Download the kit</Button>
    </form>
  {:else}
    <form onsubmit={confirm}>
      <p class="quiet">
        The kit was saved to your downloads. Move it somewhere safe, then choose the saved file here so FamLogic can check it opens.
      </p>
      <label class="file">
        <span>The saved kit file</span>
        <input type="file" accept=".json,application/json" onchange={pick} required />
      </label>
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      <Button type="submit" busy={busy} disabled={!fileText}>Check the kit and continue</Button>
    </form>
  {/if}
</Card>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  .quiet {
    margin: 0;
  }
  .file {
    display: grid;
    gap: var(--s1);
    font-weight: 600;
  }
  .file input {
    font: inherit;
    font-weight: 400;
    min-width: 0;
  }
</style>
