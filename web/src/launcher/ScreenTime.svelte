<script lang="ts">
  // Screen time: a guardian registers a child's phone or tablet, sets what it may
  // open and when, gives extra time, and answers requests. The server decides
  // every save and every answer, and says what the device can really enforce.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GroupMembership, type LauncherDevice, type LauncherPolicy, type LauncherRequest, type Member, type PermissionEntry } from '../api/client';
  import { allowed } from '../chores/stars';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { hhmm, minutes, weekdayNames } from '../timelines/words';
  import { carAlwaysOpen, carFunctions, carWords, carAccountWords, accessWords, placeWords, draftOf, emptyPolicy, levels, levelSays, listOf, modes, requestWords, ruleWords, tidy } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let devices = $state<LauncherDevice[]>([]);
  let requests = $state<LauncherRequest[]>([]);
  let members = $state<Member[]>([]);
  let error = $state('');
  let busy = $state('');
  let loaded = $state(false);
  let car = $state<{ device: LauncherDevice; vehicleId: string; drivers: string[]; open: string[] } | null>(null);
  async function openCar(d: LauncherDevice) {
    await act('car' + d.id, async () => {
      const p = await api.launcherCar(group.groupId, d.id);
      car = { device: d, vehicleId: p.vehicleId, drivers: p.drivers.map((x) => x.membershipId), open: [...p.openWhileDriving] };
    });
  }
  const toggleCar = (list: string[], id: string) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);
  async function saveCar() {
    const c = car;
    if (!c) return;
    if (await act('carsave', () => api.saveLauncherCar(group.groupId, c.device.id, { vehicleId: c.vehicleId.trim(), drivers: c.drivers, openWhileDriving: c.open }))) car = null;
  }
  // Adding a device needs the group's Screen time rule; until it is known the old reading of "may I" stands. The server decides either way.
  let perms = $state<PermissionEntry[] | null>(null);
  onMount(() => {
    void api.permissions(group.groupId, group.membershipId).then((p) => (perms = p.entries)).catch(() => (perms = null));
  });
  const canAdd = $derived(perms === null ? group.isGroupAdmin || devices.some((d) => d.canEdit) || devices.length === 0 : allowed(perms, 'launcher', 'create_shared'));

  const who = (id?: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';

  async function load() {
    try {
      const [d, r, m] = await Promise.all([api.launcherDevices(group.groupId), api.launcherRequests(group.groupId).catch(() => ({ requests: [] as LauncherRequest[] })), api.members(group.groupId).catch(() => ({ members: [] as Member[] }))]);
      devices = d.devices;
      requests = r.requests.filter((x) => !x.decided);
      members = m.members;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load Screen time.';
    } finally {
      loaded = true;
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>): Promise<boolean> {
    busy = key;
    try {
      await fn();
      error = '';
      await load();
      return true;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
      return false;
    } finally {
      busy = '';
    }
  }

  // ---- A device ----
  type DeviceDraft = { id: string | null; name: string; subjectId: string; mode: string; managed: boolean; zone: string; level: string };
  let device = $state<DeviceDraft | null>(null);
  const newDevice = () => (device = { id: null, name: '', subjectId: '', mode: 'standard', managed: true, zone: Intl.DateTimeFormat().resolvedOptions().timeZone, level: 'launch' });
  const editDevice = (d: LauncherDevice) => (device = { id: d.id, name: d.name, subjectId: d.subjectId ?? '', mode: d.mode, managed: d.managed, zone: d.zone, level: d.level });
  async function saveDevice() {
    const d = device;
    if (!d) return;
    if (await act('device', () => api.saveLauncherDevice(group.groupId, d.id, { name: d.name.trim(), subjectId: d.subjectId || undefined, mode: d.mode, managed: d.managed, zone: d.zone, level: d.level }))) device = null;
  }

  // ---- Rules ----
  let ruling = $state<LauncherDevice | null>(null);
  let version = $state(0);
  let policy = $state<LauncherPolicy>(emptyPolicy());
  let essentialsText = $state('');
  let schoolText = $state('');
  let bedStart = $state('21:00');
  let bedEnd = $state('07:00');
  let schStart = $state('08:30');
  let schEnd = $state('15:00');
  let ruleError = $state('');
  async function openRules(d: LauncherDevice) {
    try {
      const v = await api.launcherPolicy(group.groupId, d.id);
      version = v.version;
      policy = draftOf(v.policy);
      essentialsText = (policy.essentials ?? []).join(', ');
      schoolText = (policy.school.allowApps ?? []).join(', ');
      bedStart = hhmm(policy.bedtime.start);
      bedEnd = hhmm(policy.bedtime.end);
      schStart = hhmm(policy.school.start);
      schEnd = hhmm(policy.school.end);
      ruleError = '';
      ruling = d;
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not open the rules.';
    }
  }
  const addApp = () => policy.apps.push({ app: '', label: '', access: 'allowed' });
  const addCondition = (i: number) => {
    const r = policy.apps[i];
    r.conditions ??= { mode: 'all', items: [] };
    r.conditions.items.push({ kind: 'responsibility', respKind: 'routine' });
  };
  const addWindow = (i: number) => {
    const r = policy.apps[i];
    r.windows ??= [];
    r.windows.push({ days: [0, 1, 2, 3, 4], start: 16 * 60, end: 19 * 60 });
  };
  const toggleWindowDay = (i: number, j: number, d: number) => {
    const w = policy.apps[i].windows?.[j];
    if (!w) return;
    w.days = w.days.includes(d) ? w.days.filter((x) => x !== d) : [...w.days, d].sort();
  };
  const setWindowTime = (i: number, j: number, which: 'start' | 'end', text: string) => {
    const w = policy.apps[i].windows?.[j];
    if (w && text) w[which] = minutes(text);
  };
  const toggleDay = (d: number) => (policy.school.days = policy.school.days.includes(d) ? policy.school.days.filter((x) => x !== d) : [...policy.school.days, d].sort());
  async function saveRules() {
    const d = ruling;
    if (!d) return;
    const bs = minutes(bedStart), be = minutes(bedEnd), ss = minutes(schStart), se = minutes(schEnd);
    if ([bs, be, ss, se].includes(-1)) {
      ruleError = 'Enter times like 21:00.';
      return;
    }
    policy.bedtime.start = bs;
    policy.bedtime.end = be;
    policy.school.start = ss;
    policy.school.end = se;
    policy.essentials = listOf(essentialsText);
    policy.school.allowApps = listOf(schoolText);
    busy = 'rules';
    try {
      await api.saveLauncherPolicy(group.groupId, d.id, version, tidy(policy));
      ruling = null;
      await load();
    } catch (e) {
      ruleError = e instanceof ApiError ? (e.status === 409 ? e.message + ' Close this and open the rules again.' : e.message) : 'Could not save the rules.';
    } finally {
      busy = '';
    }
  }

  // ---- Extra access ----
  let granting = $state<LauncherDevice | null>(null);
  let grant = $state({ kind: 'temporary', app: '', minutes: 15, forMinutes: 60 });
  async function giveAccess() {
    const g = granting;
    if (!g) return;
    const body = grant.kind === 'extra_time' ? { kind: 'extra_time', minutes: grant.minutes } : { kind: grant.kind, app: grant.app.trim(), forMinutes: grant.kind === 'temporary' ? grant.forMinutes : undefined };
    if (await act('grant', () => api.grantLauncherAccess(group.groupId, g.id, body))) granting = null;
  }
</script>

<section class="screentime">
  <h2 class="sr">Screen time</h2>
  {#if error}<Banner kind="error">{error}</Banner>{/if}

  {#if requests.length > 0}
    <h3>Waiting for an answer</h3>
    <ul class="list">
      {#each requests as r (r.id)}
        <li class="card">
          <div class="title">{who(r.subjectId)} asks {requestWords(r)}</div>
          {#if r.note}<div class="meta">"{r.note}"</div>{/if}
          <div class="acts">
            <Button busy={busy === 'ok' + r.id} onclick={() => act('ok' + r.id, () => api.answerLauncherRequest(group.groupId, r.id, true))}>Approve for {who(r.subjectId)}</Button>
            <Button variant="secondary" busy={busy === 'no' + r.id} onclick={() => act('no' + r.id, () => api.answerLauncherRequest(group.groupId, r.id, false))}>Decline for {who(r.subjectId)}</Button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <h3>Devices</h3>
  {#if !loaded}
    <p class="quiet">Loading.</p>
  {:else if devices.length === 0}
    <EmptyState what={canAdd ? "No devices yet. Add a child's phone or tablet to choose which apps it may open, and when." : 'No devices yet.'} />
  {:else}
    <ul class="list">
      {#each devices as d (d.id)}
        <li class="card">
          <div class="title">{d.name}{#if d.subjectId} <span class="meta">for {who(d.subjectId)}</span>{/if}</div>
          <div class="meta">{d.managed ? 'Rules apply.' : 'Not managed: no rules apply.'} {modes.find((m) => m.id === d.mode)?.label} mode.</div>
          {#if d.managed}<div class="meta">{levels.find((l) => l.id === d.level)?.label}. {levelSays(d.level)}</div>{/if}
          {#if d.canEdit}
            <div class="acts">
              <Button variant="secondary" onclick={() => void openRules(d)}>Rules for {d.name}</Button>
              <Button variant="secondary" onclick={() => ((granting = d), (grant = { kind: 'temporary', app: '', minutes: 15, forMinutes: 60 }))}>Give {d.name} extra access</Button>
              <Button variant="secondary" busy={busy === 'rv' + d.id} onclick={() => act('rv' + d.id, () => api.revokeLauncherAccess(group.groupId, d.id))}>Take back approvals on {d.name}</Button>
              {#if d.mode === 'car'}<Button variant="secondary" busy={busy === 'car' + d.id} onclick={() => void openCar(d)}>Car settings for {d.name}</Button>{/if}
              <Button variant="secondary" onclick={() => editDevice(d)}>Edit {d.name}</Button>
              <Button variant="secondary" busy={busy === 'rd' + d.id} onclick={() => act('rd' + d.id, () => api.retireLauncherDevice(group.groupId, d.id))}>Remove {d.name}</Button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if canAdd}<div class="top"><Button onclick={newDevice}>Add a device</Button></div>{/if}
</section>

{#if car}
  <Dialog open={true} title={`Car settings for ${car.device.name}`} onclose={() => (car = null)}>
    <p class="quiet">{carWords}</p>
    <p class="quiet">{carAccountWords}</p>
    <label class="f">Vehicle (Maintenance asset id, optional) <input bind:value={car.vehicleId} maxlength="64" /></label>
    <h3>People who can be chosen as the driver</h3>
    {#each members as m (m.membershipId)}
      <label class="check"><input type="checkbox" checked={car.drivers.includes(m.membershipId)} onchange={() => car && (car.drivers = toggleCar(car.drivers, m.membershipId))} /> {m.displayName}</label>
    {/each}
    <h3>Open while driving</h3>
    {#each carFunctions as f (f.id)}
      <label class="check"><input type="checkbox" disabled={carAlwaysOpen.includes(f.id)} checked={car.open.includes(f.id)} onchange={() => car && (car.open = toggleCar(car.open, f.id))} /> {f.label}</label>
    {/each}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (car = null)}>Cancel</Button>
      <Button busy={busy === 'carsave'} onclick={() => void saveCar()}>Save car settings</Button>
    {/snippet}
  </Dialog>
{/if}

{#if device}
  <Dialog open={true} title={device.id ? `Edit ${device.name}` : 'Add a device'} onclose={() => (device = null)}>
    <label class="f">Name <input bind:value={device.name} maxlength="60" /></label>
    <label class="f">Whose device
      <select bind:value={device.subjectId}>
        <option value="">Nobody in particular</option>
        {#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
      </select>
    </label>
    <label class="check"><input type="checkbox" bind:checked={device.managed} /> Apply rules on this device (you cannot manage your own)</label>
    <label class="f">Mode
      <select bind:value={device.mode}>{#each modes as m (m.id)}<option value={m.id}>{m.label}</option>{/each}</select>
    </label>
    <label class="f">What it can enforce
      <select bind:value={device.level}>{#each levels as l (l.id)}<option value={l.id}>{l.label}</option>{/each}</select>
    </label>
    <p class="quiet">{levelSays(device.level)}</p>
    <label class="f">Time zone <input bind:value={device.zone} /></label>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (device = null)}>Cancel</Button>
      <Button disabled={(device?.name ?? '').trim() === ''} busy={busy === 'device'} onclick={() => void saveDevice()}>Save device</Button>
    {/snippet}
  </Dialog>
{/if}

{#if ruling}
  <Dialog open={true} title="Rules for {ruling.name}" onclose={() => (ruling = null)}>
    <p class="quiet">FamLogic, the phone, and emergency calls always open. Everything below can be changed at any time.</p>
    <label class="f">Apps with no rule
      <select bind:value={policy.default}><option value="allowed">Allowed</option><option value="blocked">Blocked</option></select>
    </label>
    <label class="f">Most minutes of apps a day, all together (0 for no limit)
      <input type="number" min="0" max="1440" bind:value={policy.dailyMinutes} />
    </label>
    <label class="f">Always open (names, separated by commas)
      <input bind:value={essentialsText} />
    </label>

    <fieldset class="row">
      <legend>Bedtime</legend>
      <label class="check"><input type="checkbox" bind:checked={policy.bedtime.enabled} /> Close apps at bedtime</label>
      <div class="pair">
        <label class="f">From <input type="time" bind:value={bedStart} /></label>
        <label class="f">Until <input type="time" bind:value={bedEnd} /></label>
        <label class="f">Wind down for (minutes) <input type="number" min="0" max="180" bind:value={policy.bedtime.windDownMinutes} /></label>
      </div>
    </fieldset>

    <fieldset class="row">
      <legend>School hours</legend>
      <label class="check"><input type="checkbox" bind:checked={policy.school.enabled} /> Close apps in school hours</label>
      <div class="dayset">
        {#each weekdayNames as n, i (n)}<label class="check"><input type="checkbox" checked={policy.school.days.includes(i)} onchange={() => toggleDay(i)} /> {n}</label>{/each}
      </div>
      <div class="pair">
        <label class="f">From <input type="time" bind:value={schStart} /></label>
        <label class="f">Until <input type="time" bind:value={schEnd} /></label>
      </div>
      <label class="f">Still open in school hours (names, separated by commas) <input bind:value={schoolText} /></label>
    </fieldset>

    <h3>Apps</h3>
    {#each policy.apps as r, i (i)}
      <fieldset class="row">
        <legend>{r.label || r.app || 'New app'}</legend>
        <label class="f">App name or ID <input bind:value={r.app} /></label>
        <label class="f">Shown as <input bind:value={r.label} /></label>
        <label class="f">Access
          <select bind:value={r.access}>{#each Object.entries(accessWords) as [k, v] (k)}<option value={k}>{v}</option>{/each}</select>
        </label>
        <label class="f">Where it sits
          <select value={r.place ?? ''} onchange={(e) => (r.place = e.currentTarget.value === '' ? undefined : (e.currentTarget.value as 'home' | 'hidden'))}>{#each Object.entries(placeWords) as [k, v] (k)}<option value={k}>{v}</option>{/each}</select>
        </label>
        <label class="f">Most minutes a day (0 for no limit) <input type="number" min="0" max="1440" bind:value={r.dailyMinutes} /></label>
        {#each r.windows ?? [] as w, j (j)}
          <div class="cond">
            <p class="quiet">Open only in set times. {j === 0 ? 'Add more for other times.' : ''}</p>
            <div class="dayset">
              {#each weekdayNames as n, d (n)}<label class="check"><input type="checkbox" checked={w.days.includes(d)} onchange={() => toggleWindowDay(i, j, d)} /> {n}</label>{/each}
            </div>
            <div class="pair">
              <label class="f">From <input type="time" value={hhmm(w.start)} onchange={(e) => setWindowTime(i, j, 'start', e.currentTarget.value)} /></label>
              <label class="f">Until <input type="time" value={hhmm(w.end)} onchange={(e) => setWindowTime(i, j, 'end', e.currentTarget.value)} /></label>
            </div>
            <Button variant="secondary" onclick={() => r.windows?.splice(j, 1)}>Remove times {j + 1} from {r.label || r.app || 'this app'}</Button>
          </div>
        {/each}
        {#if r.conditions && r.conditions.items.length > 0}
          <label class="f">Opens when
            <select bind:value={r.conditions.mode}><option value="all">all of these are true</option><option value="any">any of these is true</option></select>
          </label>
          {#each r.conditions.items as c, j (j)}
            <div class="cond">
              <label class="f">Condition
                <select bind:value={c.kind}>
                  <option value="responsibility">Jobs are done</option>
                  <option value="timeline_block">It is a part of the day</option>
                  <option value="wake">The Wake Up Clock says</option>
                </select>
              </label>
              {#if c.kind === 'responsibility'}
                <label class="f">Kind of job
                  <select bind:value={c.respKind}><option value="routine">Routines</option><option value="chore">Chores</option><option value="task">Tasks</option><option value="checklist">Checklists</option></select>
                </label>
              {:else if c.kind === 'timeline_block'}
                <label class="f">Part of the day (blank for any) <input bind:value={c.label} /></label>
              {:else}
                <label class="f">State
                  <select bind:value={c.state}><option value="up">Time to get up</option><option value="nearly">Nearly time</option><option value="stay">Stay in bed</option></select>
                </label>
              {/if}
              <Button variant="secondary" onclick={() => r.conditions?.items.splice(j, 1)}>Remove condition {j + 1} from {r.label || r.app || 'this app'}</Button>
            </div>
          {/each}
        {/if}
        <div class="acts">
          <Button variant="secondary" onclick={() => addWindow(i)}>Add set times to {r.label || r.app || 'this app'}</Button>
          <Button variant="secondary" onclick={() => addCondition(i)}>Add a condition to {r.label || r.app || 'this app'}</Button>
          <Button variant="secondary" onclick={() => policy.apps.splice(i, 1)}>Remove {r.label || r.app || 'this app'}</Button>
        </div>
        <p class="quiet">{ruleWords(r)}</p>
      </fieldset>
    {/each}
    <Button variant="secondary" onclick={addApp}>Add an app</Button>
    {#if ruleError}<Banner kind="error">{ruleError}</Banner>{/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (ruling = null)}>Cancel</Button>
      <Button busy={busy === 'rules'} onclick={() => void saveRules()}>Save rules</Button>
    {/snippet}
  </Dialog>
{/if}

{#if granting}
  <Dialog open={true} title="Extra access for {granting.name}" onclose={() => (granting = null)}>
    <label class="f">What to give
      <select bind:value={grant.kind}>
        <option value="temporary">Open an app for a while</option>
        <option value="approval">Approve an app that needs it</option>
        <option value="extra_time">Extra minutes today</option>
      </select>
    </label>
    {#if grant.kind !== 'extra_time'}<label class="f">App name or ID <input bind:value={grant.app} /></label>{/if}
    {#if grant.kind === 'temporary'}<label class="f">For how many minutes <input type="number" min="1" max="1440" bind:value={grant.forMinutes} /></label>{/if}
    {#if grant.kind === 'extra_time'}<label class="f">Extra minutes <input type="number" min="1" max="1440" bind:value={grant.minutes} /></label>{/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (granting = null)}>Cancel</Button>
      <Button disabled={grant.kind !== 'extra_time' && grant.app.trim() === ''} busy={busy === 'grant'} onclick={() => void giveAccess()}>Give access</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  legend { padding: 0 var(--s1); color: var(--c-muted); font-size: var(--font-hint); font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; }
  .screentime { display: grid; gap: var(--s3); min-width: 0; }
  h2 { margin: 0; font-size: var(--font-title); }
  h3 { margin: var(--s2) 0 0; font-size: var(--font-body); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); min-width: 0; }
  .list > li { min-width: 0; }
  .card { display: grid; gap: var(--s2); background: var(--c-surface); border: 1px solid var(--c-line); border-radius: var(--r-tile); padding: var(--s2) var(--s3); overflow-wrap: anywhere; }
  .title { font-weight: 600; display: flex; flex-wrap: wrap; gap: var(--s1) var(--s2); align-items: baseline; }
  .meta, .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; min-width: 0; }
  .acts :global(button) { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
  .f { display: grid; gap: var(--s1); margin-bottom: var(--s3); min-width: 0; }
  .pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr)); gap: var(--s2); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
  .check input { width: var(--control-min); height: var(--control-min); margin: 0; flex: none; }
  .row { border: 1px solid var(--c-line); border-radius: var(--r-field); margin: 0 0 var(--s3); padding: var(--s2); min-width: 0; }
  .cond { border-left: 3px solid var(--c-line); padding-left: var(--s2); margin-bottom: var(--s2); }
  .dayset { display: flex; flex-wrap: wrap; gap: 0 var(--s2); }
  input:not([type='checkbox']):not([type='range']), select { font: inherit; min-height: var(--control-min); width: 100%; box-sizing: border-box; border: 2px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: 0 var(--s2); }
</style>
