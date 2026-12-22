<script lang="ts">
  import { onMount } from 'svelte';
  import { Api, ApiError, type BackupDestination } from '../api/client';
  import { ago } from './format';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';

  let { api, changed }: { api: Api; changed?: () => void } = $props();
  let list = $state<BackupDestination[]>([]);
  let loaded = $state(false);
  let name = $state('');
  let path = $state('');
  let keep = $state('14');
  let every = $state('24');
  let error = $state('');
  let busy = $state('');

  async function load() {
    list = (await api.backupDestinations()).destinations;
    loaded = true;
  }
  onMount(() => act('', load));

  async function act(id: string, f: () => Promise<void>) {
    error = '';
    busy = id || 'form';
    try {
      await f();
      changed?.();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = '';
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    await act('', async () => {
      await api.addBackupDestination({ name: name.trim(), path: path.trim(), keep: Number(keep), everyHours: Number(every), enabled: true });
      name = '';
      path = '';
      await load();
    });
  }

  const asInput = (d: BackupDestination, enabled: boolean) => ({ name: d.name, path: d.path, keep: d.keep, everyHours: d.everyHours, enabled });

  function outcome(d: BackupDestination): string {
    if (d.lastState === 'never') return 'Not copied yet.';
    if (d.lastState === 'waiting') return 'Waiting for the first backup.';
    if (d.lastState === 'unavailable') return 'Not reachable: ' + d.lastError;
    const sent = d.lastTransferOk === true ? 'Copy arrived' : 'Copy failed';
    const opened = d.lastVerifyOk === true ? 'opened and checked' : d.lastVerifyOk === false ? 'could not be opened' : 'not checked';
    return `${sent}; ${opened}${d.lastGoodAt ? ', last good ' + ago(d.lastGoodAt) : ''}.`;
  }
</script>

<Card title="Copies of your backups">
  <p class="quiet">
    A backup on the same computer does not survive that computer. Send copies to another disk, a network share or a USB drive. They stay sealed with your
    backup key. The folder must already exist and be on another disk, not inside FamLogic's data or key folders.
  </p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && list.length === 0}<Banner kind="warn">No copies are sent anywhere yet.</Banner>{/if}
  <ul>
    {#each list as d (d.id)}
      <li>
        <strong>{d.name}</strong>{d.enabled ? '' : ' (off)'}
        <div class="meta">{d.path}; every {d.everyHours} h, keeps {d.keep}</div>
        <div>{outcome(d)}</div>
        {#if d.problem}<Banner kind="error">{d.problem}</Banner>{/if}
        <div class="actions">
          <Button variant="secondary" busy={busy === d.id} onclick={() => act(d.id, async () => { await api.runBackupDestination(d.id); await load(); })}>Copy now</Button>
          <Button variant="secondary" busy={busy === d.id} onclick={() => act(d.id, async () => { await api.changeBackupDestination(d.id, asInput(d, !d.enabled)); await load(); })}>{d.enabled ? 'Turn off' : 'Turn on'}</Button>
          <Button variant="danger" busy={busy === d.id} onclick={() => act(d.id, async () => { await api.deleteBackupDestination(d.id); await load(); })}>Forget</Button>
        </div>
      </li>
    {/each}
  </ul>
  <form onsubmit={add}>
    <h4>Add a place</h4>
    <Field label="Name (for example USB disk)" bind:value={name} required />
    <Field label="Folder (a full path, for example /mnt/backup)" bind:value={path} required />
    <Field label="Copy every (hours)" type="number" bind:value={every} required />
    <Field label="Backups to keep there" type="number" bind:value={keep} required />
    <Button type="submit" busy={busy === 'form'}>Add</Button>
  </form>
</Card>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
    margin-top: var(--s4);
  }
  h4 {
    margin: 0;
  }
  .quiet {
    margin: 0 0 var(--s3);
  }
  ul {
    list-style: none;
    padding: 0;
    margin: var(--s3) 0;
    display: grid;
    gap: var(--s4);
  }
  .meta {
    color: var(--muted, inherit);
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
    margin-top: var(--s2);
  }
</style>
