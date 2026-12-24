<script lang="ts">
  // What a person hears from one group: how much, when not to be disturbed and what a
  // notification shows. The choices are the person's own and belong to this group
  // alone; a Group Admin can fix one for everyone, and it then shows as set.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type MySetting, type Place } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import Reminders from '../profiles/Reminders.svelte';
  import * as browserAlerts from './browserAlerts';

  let { api, group }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let by = $state<Record<string, MySetting>>({});
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);

  const modes = [
    { id: 'all', label: 'All activity', hint: 'Everything this group sends.' },
    { id: 'important', label: 'Important only', hint: 'Messages to you, mentions, jobs for you and alerts marked important. The rest only add to the count.' },
    { id: 'silent', label: 'Silent', hint: 'The count goes up, with no sound or alert.' },
    { id: 'muted', label: 'Muted', hint: 'No alerts and no count until you open the group.' },
  ];
  const previews = [
    { id: 'full', label: 'Everything', hint: 'The sender and what it says.' },
    { id: 'sender', label: 'Who it is from', hint: 'The sender only.' },
    { id: 'hidden', label: 'Nothing', hint: 'Only that something happened in this group.' },
  ];
  const mutes = [
    { label: '1 hour', ms: 3600e3 },
    { label: '8 hours', ms: 8 * 3600e3 },
    { label: '1 day', ms: 86400e3 },
    { label: '1 week', ms: 7 * 86400e3 },
  ];

  const val = (k: string) => by[k]?.value;
  const locked = (k: string) => by[k]?.locked === true;
  const device = (() => {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
    } catch {
      return '';
    }
  })();
  const zones = $derived.by(() => {
    let all: string[] = [];
    try {
      all = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ?? [];
    } catch {
      all = [];
    }
    const cur = typeof val('notice.timezone') === 'string' ? (val('notice.timezone') as string) : '';
    return [...new Set([cur, device, 'UTC', ...all].filter(Boolean))];
  });
  const muteEnd = $derived.by(() => {
    const u = val('notice.mute_until');
    if (typeof u !== 'string' || !u) return null;
    const t = new Date(u);
    return t.getTime() > Date.now() ? t : null;
  });
  const fmt = (d: Date) => d.toLocaleString(undefined, { weekday: 'short', hour: 'numeric', minute: '2-digit' });
  const lockLine = $derived(`A Group Admin set this for everyone in ${group.groupName}.`);

  // Alerts while FamLogic is closed are per browser, never per group, and stay off until the person turns them on.
  let alerts = $state<browserAlerts.BrowserAlerts>('off');
  let alertsBusy = $state(false);
  let alertsError = $state('');
  onMount(() => void browserAlerts.current().then((s) => (alerts = s)));
  async function toggleAlerts() {
    alertsBusy = true;
    alertsError = '';
    try {
      alerts = alerts === 'on' ? await browserAlerts.turnOff(api) : await browserAlerts.turnOn(api);
    } catch (e) {
      alertsError = e instanceof ApiError ? e.message : browserAlerts.WORDS.failed;
      alerts = await browserAlerts.current();
    } finally {
      alertsBusy = false;
    }
  }

  async function load() {
    try {
      const all = (await api.mySettings(group.groupId)).settings;
      by = Object.fromEntries(all.filter((s) => s.key.startsWith('notice.')).map((s) => [s.key, s]));
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load your notification settings.';
    } finally {
      loading = false;
    }
  }
  onMount(() => void load());

  async function put(key: string, value: boolean | string | number) {
    busy = true;
    try {
      by = { ...by, [key]: await api.setMySetting(group.groupId, key, value) };
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this setting.';
      await load();
    } finally {
      busy = false;
    }
  }
  async function clear(key: string) {
    busy = true;
    try {
      by = { ...by, [key]: await api.resetMySetting(group.groupId, key) };
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not save this setting.';
      await load();
    } finally {
      busy = false;
    }
  }
  // Quiet hours run on a clock, so the first time they are switched on the zone is set, not left
  // at the server default: to the zone of the person's home if they have saved one, asking which
  // when they have homes in different zones, and to this device's zone otherwise. A zone the
  // person has already chosen is never changed.
  let homeChoices = $state<{ name: string; zone: string }[] | null>(null);
  async function homes(): Promise<{ name: string; zone: string }[]> {
    try {
      const ps: Place[] = (await api.places(group.groupId)).places;
      return ps.filter((p) => p.home && p.timeZone).map((p) => ({ name: p.name, zone: p.timeZone as string }));
    } catch {
      return [];
    }
  }
  async function quiet(on: boolean) {
    if (on && by['notice.timezone']?.source === 'default') {
      const hs = await homes();
      const zones = [...new Set(hs.map((h) => h.zone))];
      if (zones.length > 1) {
        homeChoices = hs;
        return;
      }
      const zone = zones[0] ?? device;
      if (zone) await put('notice.timezone', zone);
    }
    await put('notice.quiet.enabled', on);
  }
  async function chooseZone(zone: string) {
    homeChoices = null;
    if (zone) await put('notice.timezone', zone);
    await put('notice.quiet.enabled', true);
  }
</script>

<Card title="Notifications in {group.groupName}">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={4} />
  {:else if by['notice.mode']}
    <p class="hint">These choices are for {group.groupName} only and are yours alone. Each group has its own; switch groups to change another.</p>
    <p class="urgent">Urgent notices, such as an SOS, always come through, even when a group is muted, silent or in quiet hours.</p>

    <div class="grp" role="radiogroup" aria-labelledby="n-mode">
      <h3 id="n-mode">How much to hear</h3>
      {#each modes as m (m.id)}
        <label class="opt">
          <input type="radio" name="mode" value={m.id} disabled={busy || locked('notice.mode')} checked={val('notice.mode') === m.id} onchange={() => void put('notice.mode', m.id)} />
          <span><span class="name">{m.label}</span><span class="hint">{m.hint}</span></span>
        </label>
      {/each}
      {#if locked('notice.mode')}<p class="hint">{lockLine}</p>{/if}
    </div>

    <section aria-label="Mute for a while">
      <h3>Mute for a while</h3>
      {#if muteEnd}
        <p>Muted until {fmt(muteEnd)}.</p>
        <Button variant="secondary" onclick={() => void clear('notice.mute_until')}>Unmute</Button>
      {:else}
        <div class="row">
          {#each mutes as m (m.label)}
            <Button variant="secondary" disabled={busy || locked('notice.mute_until')} onclick={() => void put('notice.mute_until', new Date(Date.now() + m.ms).toISOString())}>{m.label}</Button>
          {/each}
        </div>
      {/if}
      {#if locked('notice.mute_until')}<p class="hint">{lockLine}</p>{/if}
    </section>

    <section aria-label="Quiet hours">
      <h3>Quiet hours</h3>
      <label class="check">
        <input type="checkbox" checked={val('notice.quiet.enabled') === true} disabled={busy || locked('notice.quiet.enabled')} onchange={(e) => void quiet(e.currentTarget.checked)} />
        Hold alerts during quiet hours. They still add to the count.
      </label>
      {#if homeChoices}
        <div class="urgent" role="group" aria-label="Which time zone">
          <p>You have homes in different time zones. Which should quiet hours use?</p>
          <div class="row">
            {#each homeChoices as h (h.name + h.zone)}
              <Button variant="secondary" onclick={() => void chooseZone(h.zone)}>{h.name} ({h.zone})</Button>
            {/each}
            {#if device}<Button variant="secondary" onclick={() => void chooseZone(device)}>This device ({device})</Button>{/if}
          </div>
        </div>
      {/if}
      {#if val('notice.quiet.enabled') === true}
        <div class="row">
          <label class="f">From
            <input type="time" value={val('notice.quiet.start') as string} disabled={busy || locked('notice.quiet.start')} onchange={(e) => e.currentTarget.value && void put('notice.quiet.start', e.currentTarget.value)} />
          </label>
          <label class="f">Until
            <input type="time" value={val('notice.quiet.end') as string} disabled={busy || locked('notice.quiet.end')} onchange={(e) => e.currentTarget.value && void put('notice.quiet.end', e.currentTarget.value)} />
          </label>
        </div>
        <p class="hint">Quiet hours run on {val('notice.timezone')} time{#if device && val('notice.timezone') !== device}; this device is on {device}{/if}.</p>
        <label class="f">Time zone
          <select value={val('notice.timezone') as string} disabled={busy || locked('notice.timezone')} onchange={(e) => void put('notice.timezone', e.currentTarget.value)}>
            {#each zones as z (z)}<option value={z}>{z}</option>{/each}
          </select>
        </label>
        {#if device && val('notice.timezone') !== device}
          <Button variant="secondary" disabled={busy || locked('notice.timezone')} onclick={() => void put('notice.timezone', device)}>Use this device's time zone ({device})</Button>
        {/if}
      {/if}
      {#if locked('notice.quiet.enabled')}<p class="hint">{lockLine}</p>{/if}
    </section>

    <div class="grp" role="radiogroup" aria-labelledby="n-preview">
      <h3 id="n-preview">What a notification shows</h3>
      {#each previews as m (m.id)}
        <label class="opt">
          <input type="radio" name="preview" value={m.id} disabled={busy || locked('notice.preview')} checked={val('notice.preview') === m.id} onchange={() => void put('notice.preview', m.id)} />
          <span><span class="name">{m.label}</span><span class="hint">{m.hint}</span></span>
        </label>
      {/each}
      {#if locked('notice.preview')}<p class="hint">{lockLine}</p>{/if}
    </div>

    <section aria-label={browserAlerts.WORDS.title}>
      <h3>{browserAlerts.WORDS.title}</h3>
      <p class="hint">{browserAlerts.WORDS.about}</p>
      {#if alerts === 'unsupported' || alerts === 'insecure' || alerts === 'blocked'}
        <p>{browserAlerts.WORDS[alerts]}</p>
      {:else}
        <label class="check">
          <input type="checkbox" checked={alerts === 'on'} disabled={alertsBusy} onchange={() => void toggleAlerts()} />
          Show alerts on this browser when FamLogic is closed
        </label>
      {/if}
      {#if alertsError}<Banner kind="error">{alertsError}</Banner>{/if}
    </section>

    <Reminders {api} groupId={group.groupId} />
  {/if}
</Card>

<style>
  section, .grp { margin-top: var(--s4); display: grid; gap: var(--s2); }
  h3 { margin: 0; font-size: var(--font-card); }
  .opt, .check { display: flex; gap: var(--s2); align-items: flex-start; min-height: var(--control-min); }
  .check { align-items: center; }
  .opt input, .check input { flex: none; width: 1.25rem; height: 1.25rem; min-height: 0; margin: 0.15rem 0 0; }
  .opt .name { display: block; }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .urgent { margin: var(--s2) 0 0; padding: var(--s2) var(--s3); border: 1px solid var(--c-line); border-radius: var(--r-tile); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .f { display: grid; gap: var(--s1); }
</style>
