<script lang="ts">
  import { Api, ApiError, type GroupMembership, type ServerStatus } from '../api/client';
  import { ago, bytes, uptime } from './format';
  import Card from '../ui/Card.svelte';
  import Field from '../ui/Field.svelte';
  import Button from '../ui/Button.svelte';
  import Banner from '../ui/Banner.svelte';
  import AuditLog from './AuditLog.svelte';
  import BackupDestinations from './BackupDestinations.svelte';
  import MapServicesAdmin from './MapServicesAdmin.svelte';
  import AppUpdatesAdmin from './AppUpdatesAdmin.svelte';
  import OutboundHosts from './OutboundHosts.svelte';
  import WebhookHosts from './WebhookHosts.svelte';

  let { api, group }: { api: Api; group: GroupMembership } = $props();
  let status = $state<ServerStatus | null>(null);
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  // Server Admin Mode is asked for again every time this card opens; the server
  // refuses every call without it.
  async function unlock(e: SubmitEvent) {
    e.preventDefault();
    await run(async () => {
      await api.elevate(password, group.groupId);
      password = '';
      status = await api.serverStatus();
    });
  }

  async function run(f: () => Promise<void>) {
    error = '';
    busy = true;
    try {
      await f();
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'Something went wrong.';
    } finally {
      busy = false;
    }
  }
</script>

<Card title="This server">
  {#if !status}
    <form onsubmit={unlock}>
      <p class="quiet">Backups, health and the recovery state of this server. It needs Server Admin Mode, which asks for your password again.</p>
      <p class="quiet">A backup holds the database, the notes folder and every uploaded file and photo. It does not hold the encryption keys, which are in your recovery kit, or the settings you gave the server when you installed it.</p>
      <Field label="Your password" type="password" bind:value={password} autocomplete="current-password" required />
      {#if error}<Banner kind="error">{error}</Banner>{/if}
      <Button type="submit" busy={busy}>Open server administration</Button>
    </form>
  {:else}
    {#if status.problems.length === 0}
      <Banner kind="info">Nothing needs attention.</Banner>
    {:else}
      {#each status.problems as p (p)}<Banner kind="error">{p}</Banner>{/each}
    {/if}
    <dl>
      <dt>Version</dt>
      <dd>{status.version}, database schema {status.schemaVersion}</dd>
      <dt>Running for</dt>
      <dd>{uptime(status.uptimeSeconds)}</dd>
      <dt>Disk</dt>
      <dd>{bytes(status.diskFreeBytes)} free of {bytes(status.diskTotalBytes)}; the database is {bytes(status.databaseBytes)}</dd>
      <dt>Backups</dt>
      <dd>
        {#if status.backupsOn}Daily, the newest {status.backupsKept} are kept{:else}Daily backup is off{/if}.
        {#if status.newestBackupAt}Newest {ago(status.newestBackupAt)} ({bytes(status.newestBackupBytes)}); {status.backupCount} on disk.{:else}None yet.{/if}
      </dd>
      <dt>Last check</dt>
      <dd>
        {#if status.lastCheckAt}{status.lastCheckOk ? 'Opened and passed' : 'Failed'} {ago(status.lastCheckAt)}{:else}No backup has been opened and checked yet{/if}
      </dd>
      <dt>Recovery kit</dt>
      <dd>{status.kitSaved ? 'Saved' : 'Not saved'}</dd>
      <dt>Scheduled work</dt>
      <dd>{status.jobsFailed} failed, {status.jobsOverdue} late</dd>
      <dt>Missed notifications (7 days)</dt>
      <dd>{status.undelivered7d}</dd>
    </dl>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    <div class="actions">
      <Button variant="secondary" busy={busy} onclick={() => run(async () => {
            status = await api.checkNewestBackup();
          })}>Check newest backup</Button>
      {#if status.outboundHeld}
        <Button busy={busy} onclick={() => run(async () => {
            status = await api.releaseOutbound();
          })}>Release reminders and notifications</Button>
      {/if}
      <Button variant="secondary" busy={busy} onclick={() => run(async () => {
            status = await api.serverStatus();
          })}>Refresh</Button>
    </div>
  {/if}
</Card>

{#if status}<OutboundHosts {api} />{/if}
{#if status}<WebhookHosts {api} />{/if}

{#if status}
  <BackupDestinations {api} changed={() => api.serverStatus().then((s) => (status = s)).catch(() => {})} />
  <MapServicesAdmin {api} />
  <AppUpdatesAdmin {api} />
  <AuditLog {api} />
{/if}

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  .quiet {
    margin: 0;
  }
  dl {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s1);
    margin: var(--s4) 0;
  }
  dt {
    font-weight: 600;
    margin-top: var(--s2);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
  }
</style>
