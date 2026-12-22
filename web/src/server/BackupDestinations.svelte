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
  let kind = $state<'directory' | 'sftp' | 's3'>('directory');
  let host = $state('');
  let port = $state('22');
  let username = $state('');
  let password = $state('');
  let privateKey = $state('');
  let endpoint = $state('');
  let region = $state('');
  let bucket = $state('');
  let accessKeyId = $state('');
  let secretAccessKey = $state('');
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
      const base = { name: name.trim(), kind, path: path.trim(), keep: Number(keep), everyHours: Number(every), enabled: true };
      if (kind === 'sftp') await api.addBackupDestination({ ...base, host: host.trim(), port: Number(port), username: username.trim(), password, privateKey });
      else if (kind === 's3') await api.addBackupDestination({ ...base, endpoint: endpoint.trim(), region: region.trim(), bucket: bucket.trim(), accessKeyId, secretAccessKey });
      else await api.addBackupDestination(base);
      name = path = host = username = password = privateKey = endpoint = region = bucket = accessKeyId = secretAccessKey = '';
      await load();
    });
  }

  const asInput = (d: BackupDestination, enabled: boolean) => ({
    name: d.name,
    kind: d.kind as 'directory' | 'sftp' | 's3',
    path: d.path,
    keep: d.keep,
    everyHours: d.everyHours,
    enabled,
    host: d.host,
    port: d.port,
    username: d.username,
    endpoint: d.endpoint,
    region: d.region,
    bucket: d.bucket,
  });

  function where(d: BackupDestination): string {
    if (d.kind === 'sftp') return `SFTP ${d.username}@${d.host}:${d.port ?? 22}${d.path}`;
    if (d.kind === 's3') return `${d.endpoint}, bucket ${d.bucket}${d.path ? '/' + d.path : ''}`;
    return d.path;
  }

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
    A backup on the same computer does not survive that computer. Send copies to another disk, a network share or a USB drive, to an SFTP server, or to
    S3-compatible storage. Copies are sealed with your backup key before they leave, so the place holding them cannot read them. A folder must already exist
    and be on another disk, not inside FamLogic's data or key folders.
  </p>
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && list.length === 0}<Banner kind="warn">No copies are sent anywhere yet.</Banner>{/if}
  <ul>
    {#each list as d (d.id)}
      <li>
        <strong>{d.name}</strong>{d.enabled ? '' : ' (off)'}
        <div class="meta">{where(d)}; every {d.everyHours} h, keeps {d.keep}</div>
        {#if d.hostKeyFingerprint}<div class="meta">Server key {d.hostKeyFingerprint}</div>{/if}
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
    <label class="pick">
      <span>Kind</span>
      <select bind:value={kind}>
        <option value="directory">Folder (another disk, network share or USB drive)</option>
        <option value="sftp">SFTP server</option>
        <option value="s3">S3-compatible storage</option>
      </select>
    </label>
    <Field label="Name (for example USB disk)" bind:value={name} required />
    {#if kind === 'directory'}
      <Field label="Folder (a full path, for example /mnt/backup)" bind:value={path} required />
    {:else if kind === 'sftp'}
      <Field label="Server (name or address)" bind:value={host} required />
      <Field label="Port" type="number" bind:value={port} required />
      <Field label="User name" bind:value={username} autocomplete="off" required />
      <Field label="Password (or paste a private key below)" type="password" bind:value={password} autocomplete="off" />
      <label class="pick">
        <span>Private key (unencrypted OpenSSH or PEM text)</span>
        <textarea bind:value={privateKey} rows="3" autocomplete="off" spellcheck="false"></textarea>
      </label>
      <Field label="Folder on the server (it must already exist)" bind:value={path} required />
      <p class="quiet">The server's key is recorded the first time and checked on every later connection.</p>
    {:else}
      <Field label="Service address (https://…)" bind:value={endpoint} required />
      <Field label="Region (optional)" bind:value={region} />
      <Field label="Bucket" bind:value={bucket} required />
      <Field label="Folder inside the bucket (optional)" bind:value={path} />
      <Field label="Access key ID" type="password" bind:value={accessKeyId} autocomplete="off" required />
      <Field label="Secret access key" type="password" bind:value={secretAccessKey} autocomplete="off" required />
    {/if}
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
  .pick {
    display: grid;
    gap: var(--s1);
    font-weight: 600;
  }
  .pick select,
  .pick textarea {
    font: inherit;
    font-weight: 400;
    width: 100%;
    min-width: 0;
    box-sizing: border-box;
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
