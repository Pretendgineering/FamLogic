<script lang="ts">
  // Cameras: pictures from home cameras, on request. A picture is read from the camera when
  // you ask, shown with the time it was taken and dropped when you hide it or leave; nothing
  // is kept. Seeing a camera takes a viewing grant for you and that camera, which a Group
  // Admin gives and takes back. This is a snapshot, never live video, and says so.
  import { onDestroy, onMount, untrack } from 'svelte';
  import { Api, ApiError, type Camera, type CameraAlertPrefs, type CameraFrigate, type GroupMembership, type Member, type SharedScreen } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import { frigateNote, kindLabel, kindsToShow, takenAt, toggleKind } from './plan';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let list = $state<Camera[]>([]);
  let loading = $state(true);
  let error = $state('');
  let off = $state(false);
  const admin = $derived(group.isGroupAdmin);

  // The pictures on screen, by camera id: an object address and when it was taken.
  let pics = $state<Record<string, { url: string; at: Date }>>({});
  let busy = $state('');
  let notes = $state<Record<string, string>>({});

  function drop(id: string) {
    const p = pics[id];
    if (p) URL.revokeObjectURL(p.url);
    const { [id]: _gone, ...rest } = pics;
    pics = rest;
  }
  function dropAll() {
    for (const id of Object.keys(pics)) drop(id);
  }
  onDestroy(dropAll);

  async function load() {
    try {
      list = (await api.cameras(group.groupId)).cameras;
      // A camera that is no longer yours leaves the screen at once, picture and all.
      for (const id of Object.keys(pics)) if (!list.some((c) => c.id === id && c.canView)) drop(id);
      for (const c of list) if (!(c.id in matches)) matches[c.id] = '';
      error = '';
      off = false;
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) off = true;
      else error = e instanceof ApiError ? e.message : 'Could not load cameras.';
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    void load();
    void loadAlerts();
  });
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
      void loadAlerts();
    }
  });

  async function show(c: Camera) {
    busy = `show:${c.id}`;
    notes = { ...notes, [c.id]: '' };
    try {
      const blob = await api.cameraSnapshot(group.groupId, c.id);
      drop(c.id);
      pics = { ...pics, [c.id]: { url: URL.createObjectURL(blob), at: new Date() } };
    } catch (e) {
      drop(c.id);
      if (e instanceof ApiError && e.status === 404) {
        notes = { ...notes, [c.id]: 'You can no longer see this camera.' };
        await load();
      } else if (e instanceof ApiError && e.status === 429) {
        notes = { ...notes, [c.id]: 'Wait a moment, then ask again.' };
      } else {
        notes = { ...notes, [c.id]: e instanceof ApiError ? e.message : 'Could not get a picture from this camera.' };
        await load();
      }
    } finally {
      busy = '';
    }
  }

  // Adding a camera (Group Admin).
  let name = $state('');
  let address = $state('');
  let user = $state('');
  let pass = $state('');
  let addError = $state('');
  async function add() {
    busy = 'add';
    addError = '';
    try {
      await api.addCamera(group.groupId, { name: name.trim(), snapshotUrl: address.trim(), ...(user ? { username: user, password: pass } : {}) });
      name = address = user = pass = '';
      await load();
    } catch (e) {
      addError = e instanceof ApiError ? e.message : 'Could not add this camera.';
    } finally {
      busy = '';
    }
  }

  // Who may view one camera (Group Admin): a switch for each member.
  let viewing = $state<Camera | null>(null);
  let members = $state<Member[]>([]);
  let granted = $state<Set<string>>(new Set());
  let screens = $state<SharedScreen[]>([]);
  let screenGrants = $state<Set<string>>(new Set());
  let grantError = $state('');
  async function openViewers(c: Camera) {
    grantError = '';
    viewing = c;
    try {
      const [m, v, d] = await Promise.all([api.members(group.groupId), api.cameraViewers(group.groupId, c.id), api.cameraDisplays(group.groupId, c.id)]);
      members = m.members;
      granted = new Set(v.viewers.map((x) => x.membershipId));
      screenGrants = new Set(d.displayIds);
      // Shared screens are optional: with none set up, or no right to list them, the list is empty.
      screens = await api.sharedScreens(group.groupId).then((r) => r.displays).catch(() => []);
    } catch (e) {
      grantError = e instanceof ApiError ? e.message : 'Could not load who can view.';
    }
  }
  async function toggle(m: Member, on: boolean) {
    if (!viewing) return;
    grantError = '';
    try {
      if (on) await api.grantCameraView(group.groupId, viewing.id, m.membershipId);
      else await api.revokeCameraView(group.groupId, viewing.id, m.membershipId);
      const next = new Set(granted);
      if (on) next.add(m.membershipId);
      else next.delete(m.membershipId);
      granted = next;
      await load();
    } catch (e) {
      grantError = e instanceof ApiError ? e.message : 'Could not change who can view.';
    }
  }

  async function toggleScreen(d: SharedScreen, on: boolean) {
    if (!viewing) return;
    grantError = '';
    try {
      if (on) await api.grantCameraDisplay(group.groupId, viewing.id, d.id);
      else await api.revokeCameraDisplay(group.groupId, viewing.id, d.id);
      const next = new Set(screenGrants);
      if (on) next.add(d.id);
      else next.delete(d.id);
      screenGrants = next;
    } catch (e) {
      grantError = e instanceof ApiError ? e.message : 'Could not change which screens show this camera.';
    }
  }

  // Alerts. Frigate is the camera system some homes already run; when a Group Admin connects it, the
  // server asks it for new events and tells people who may view the camera and want to hear.
  let frigate = $state<CameraFrigate | null>(null);
  let prefs = $state<CameraAlertPrefs | null>(null);
  let alertError = $state('');
  let frigateError = $state('');
  let fAddress = $state('');
  let fUser = $state('');
  let fPass = $state('');
  let matches = $state<Record<string, string>>({});
  async function loadAlerts() {
    // A server without alerts answers 404 for both: the section simply does not appear.
    prefs = await api.cameraAlerts(group.groupId).then((p) => ({ enabled: p.enabled === true, labels: p.labels ?? [] })).catch(() => null);
    if (admin) {
      frigate = await api.cameraFrigate(group.groupId).then((f) => (typeof f.connected === 'boolean' ? f : null)).catch(() => null);
      const named = Object.fromEntries((frigate?.matches ?? []).map((m) => [m.cameraId, m.frigateName]));
      // Every camera has a box, empty until matched, so each box always has a text to show.
      matches = Object.fromEntries(list.map((c) => [c.id, named[c.id] ?? '']));
    }
  }
  async function savePrefs(next: CameraAlertPrefs) {
    alertError = '';
    try {
      prefs = await api.setCameraAlerts(group.groupId, next);
    } catch (e) {
      alertError = e instanceof ApiError ? e.message : 'Could not save your alert choices.';
    }
  }
  async function connect() {
    busy = 'frigate';
    frigateError = '';
    try {
      frigate = await api.setCameraFrigate(group.groupId, { address: fAddress.trim(), ...(fUser ? { username: fUser, password: fPass } : {}) });
      fAddress = fUser = fPass = '';
      await loadAlerts();
    } catch (e) {
      frigateError = e instanceof ApiError ? e.message : 'Could not connect Frigate.';
    } finally {
      busy = '';
    }
  }
  async function saveMatch(c: Camera) {
    frigateError = '';
    try {
      await api.matchFrigateCamera(group.groupId, c.id, (matches[c.id] ?? '').trim());
      await loadAlerts();
    } catch (e) {
      frigateError = e instanceof ApiError ? e.message : 'Could not save this match.';
    }
  }
  let disconnecting = $state(false);
  async function disconnect() {
    try {
      await api.removeCameraFrigate(group.groupId);
      disconnecting = false;
      await loadAlerts();
    } catch (e) {
      frigateError = e instanceof ApiError ? e.message : 'Could not disconnect Frigate.';
      disconnecting = false;
    }
  }

  let removing = $state<Camera | null>(null);
  async function remove() {
    if (!removing) return;
    const c = removing;
    try {
      await api.deleteCamera(group.groupId, c.id);
      drop(c.id);
      removing = null;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not remove this camera.';
      removing = null;
    }
  }
</script>

<Card title="Cameras">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loading}
    <Skeleton lines={3} />
  {:else if off}
    <EmptyState what="Cameras are not available on this server." />
  {:else}
    {#if list.length === 0}
      <EmptyState what={admin ? 'No cameras yet. Add one below.' : 'No cameras are shared with you yet. A Group Admin can share one.'} />
    {/if}
    <ul class="cams">
      {#each list as c (c.id)}
        <li class="cam">
          <div class="head">
            <h3>{c.name}</h3>
            {#if c.status === 'offline'}<span class="tag">Offline</span>{/if}
            {#if admin && c.host}<span class="hint">{c.host}</span>{/if}
          </div>
          {#if pics[c.id]}
            <img src={pics[c.id].url} alt="Picture from {c.name}" />
            <p class="hint">Snapshot taken at {takenAt(pics[c.id].at)}. This is not live video.</p>
          {/if}
          {#if notes[c.id]}<p class="note" role="status">{notes[c.id]}</p>{/if}
          <div class="row">
            {#if c.canView}
              <Button busy={busy === `show:${c.id}`} onclick={() => void show(c)}>{pics[c.id] ? 'Refresh picture' : 'Show picture'}</Button>
              {#if pics[c.id]}<Button variant="secondary" onclick={() => drop(c.id)}>Hide</Button>{/if}
            {:else if admin}
              <p class="hint">You do not have a viewing grant for this camera.</p>
            {/if}
            {#if admin}
              <Button variant="secondary" onclick={() => void openViewers(c)}>Who can view</Button>
              <Button variant="secondary" onclick={() => (removing = c)}>Remove</Button>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if prefs && list.some((c) => c.canView)}
      <h3>My alerts</h3>
      <p class="hint">When a camera you can view sees something, you can be told. The notice names the camera and carries no picture. Only cameras your group admin has matched to Frigate send alerts.</p>
      {#if alertError}<Banner kind="error">{alertError}</Banner>{/if}
      <label class="check">
        <input type="checkbox" checked={prefs.enabled} onchange={(e) => void savePrefs({ enabled: (e.currentTarget as HTMLInputElement).checked, labels: prefs?.labels ?? [] })} />
        <span>Alert me when a camera sees something</span>
      </label>
      {#if prefs.enabled}
        <fieldset class="kinds">
          <legend>Tell me about</legend>
          {#each kindsToShow(prefs.labels) as k (k)}
            <label class="check">
              <input class="tick" type="checkbox" checked={prefs.labels.includes(k)} onchange={(e) => void savePrefs({ enabled: true, labels: toggleKind(prefs?.labels ?? [], k, (e.currentTarget as HTMLInputElement).checked) })} />
              <span>{kindLabel(k)}</span>
            </label>
          {/each}
        </fieldset>
      {/if}
    {/if}
    {#if admin && list.length && frigate}
      <h3>Camera alerts from Frigate</h3>
      {#if frigateError}<Banner kind="error">{frigateError}</Banner>{/if}
      {#if frigate.connected}
        <p class="hint">Connected to {frigate.host}. Match each camera to its name in Frigate; a camera with no match sends no alerts.</p>
        {#if frigateNote(frigate.status)}<Banner kind="warn">{frigateNote(frigate.status)}</Banner>{/if}
        <ul class="people">
          {#each list as c (c.id)}
            <li>
              <form class="match" onsubmit={(e) => { e.preventDefault(); void saveMatch(c); }}>
                <Field label={`${c.name}: name in Frigate`} bind:value={matches[c.id]} autocomplete="off" />
                <Button type="submit" variant="secondary">Save match</Button>
              </form>
            </li>
          {/each}
        </ul>
        <div class="row"><Button variant="secondary" onclick={() => (disconnecting = true)}>Disconnect Frigate</Button></div>
      {:else}
        <p class="hint">Give Frigate's address, such as http://192.168.1.5:5000. The server admin must have listed it first. Nothing is stored from Frigate; the server only asks it for new events. The password stays on the server.</p>
        <form onsubmit={(e) => { e.preventDefault(); void connect(); }}>
          <Field label="Frigate address" bind:value={fAddress} type="url" required />
          <Field label="Frigate username (if it asks)" bind:value={fUser} autocomplete="off" />
          <Field label="Frigate password" bind:value={fPass} type="password" autocomplete="off" />
          <div class="row"><Button type="submit" busy={busy === 'frigate'}>Connect Frigate</Button></div>
        </form>
      {/if}
    {/if}
    {#if admin}
      <h3>Add a camera</h3>
      <p class="hint">Give the address that answers with one picture. The server admin must have listed its address first. The password stays on the server.</p>
      {#if addError}<Banner kind="error">{addError}</Banner>{/if}
      <form onsubmit={(e) => { e.preventDefault(); void add(); }}>
        <Field label="Name" bind:value={name} required />
        <Field label="Picture address" bind:value={address} type="url" required />
        <Field label="Username (if the camera asks)" bind:value={user} autocomplete="off" />
        <Field label="Password" bind:value={pass} type="password" autocomplete="off" />
        <div class="row"><Button type="submit" busy={busy === 'add'}>Add camera</Button></div>
      </form>
    {/if}
  {/if}
</Card>

<Dialog open={viewing !== null} title={viewing ? `Who can view ${viewing.name}` : ''} onclose={() => (viewing = null)}>
  {#if grantError}<Banner kind="error">{grantError}</Banner>{/if}
  <p class="hint">Being in the group, or being an admin, does not let anyone see a camera. Switch on each person who may.</p>
  <ul class="people">
    {#each members as m (m.membershipId)}
      <li>
        <label class="check">
          <input type="checkbox" checked={granted.has(m.membershipId)} onchange={(e) => void toggle(m, (e.currentTarget as HTMLInputElement).checked)} />
          <span>{m.displayName}</span>
        </label>
      </li>
    {/each}
  </ul>
  {#if screens.length}
    <h3>Shared screens</h3>
    <p class="hint">A shared screen shows this camera only if you switch it on here, whoever is at the screen.</p>
    <ul class="people">
      {#each screens as d (d.id)}
        <li>
          <label class="check">
            <input type="checkbox" checked={screenGrants.has(d.id)} onchange={(e) => void toggleScreen(d, (e.currentTarget as HTMLInputElement).checked)} />
            <span>{d.name}{d.room ? `, ${d.room}` : ''}</span>
          </label>
        </li>
      {/each}
    </ul>
  {/if}
  {#snippet actions()}<Button onclick={() => (viewing = null)}>Done</Button>{/snippet}
</Dialog>

<Dialog open={disconnecting} title="Disconnect Frigate?" onclose={() => (disconnecting = false)}>
  <p>Camera alerts stop and the matches are forgotten. The cameras and everyone's viewing grants stay.</p>
  {#snippet actions()}
    <Button variant="secondary" onclick={() => (disconnecting = false)}>Keep it</Button>
    <Button onclick={() => void disconnect()}>Disconnect</Button>
  {/snippet}
</Dialog>

<Dialog open={removing !== null} title="Remove this camera?" onclose={() => (removing = null)}>
  <p>{removing?.name} and everyone's viewing grants for it will be removed. The camera itself is not touched.</p>
  {#snippet actions()}
    <Button variant="secondary" onclick={() => (removing = null)}>Keep it</Button>
    <Button onclick={() => void remove()}>Remove camera</Button>
  {/snippet}
</Dialog>

<style>
  h3 { margin: 0; font-size: var(--font-card); }
  .hint { margin: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .note { margin: var(--s1) 0 0; }
  .cams, .people { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s3); }
  /* A camera sits inside the card, so it is the quieter inner surface. */
  .cam { border-radius: var(--r-field); background: var(--c-surface-2); padding: var(--s3); display: grid; gap: var(--s2); }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  .tag { font-size: var(--font-hint); color: var(--c-muted); border: 1px solid color-mix(in srgb, var(--c-line) 60%, transparent); border-radius: var(--r-badge); padding: 0 var(--s2); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin: var(--s1) 0; }
  img { display: block; max-width: 100%; height: auto; border-radius: var(--r-field); background: var(--c-line); }
  form { display: grid; gap: var(--s2); }
  .match { grid-template-columns: 1fr auto; align-items: end; }
  .kinds { border: 0; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s1); }
  .kinds legend { padding: 0; color: var(--c-muted); font-size: var(--font-hint); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: var(--control-min); }
</style>
