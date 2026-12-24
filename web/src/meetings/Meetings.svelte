<script lang="ts">
  // Family Meetings: plan a short agenda, click through it topic by topic, take
  // jobs, and finish with a summary to confirm. The server decides who may run a
  // meeting and who may take a job; the buttons below only reflect what it says.
  import { onMount, untrack } from 'svelte';
  import { Api, ApiError, type GroupMembership, type Meeting, type MeetingItem, type MeetingItemInput, type MeetingPreview, type MeetingSettings, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Field from '../ui/Field.svelte';
  import Skeleton from '../ui/Skeleton.svelte';
  import Polls from '../polls/Polls.svelte';
  import { newChangeId } from '../lib/ids';

  let { api, group, members = [], refresh = 0 }: { api: Api; group: GroupMembership; members?: Member[]; refresh?: number } = $props();

  let list = $state<Meeting[]>([]);
  let current = $state<Meeting | null>(null);
  let step = $state(0);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let dialog = $state<'plan' | 'finish' | 'setup' | null>(null);
  let settings = $state<MeetingSettings>({ revision: 0, chairChore: '', standing: [] });
  let standingText = $state('');
  let chairChore = $state('');
  let choreChoices = $state<{ id: string; title: string }[]>([]);
  let starWho = $state('');
  let starAmount = $state(1);
  let starWhy = $state('');
  let title = $state('');
  let when = $state('');
  let topics = $state('');
  let jobText = $state('');
  let jobWho = $state('');
  let notes = $state('');
  let minutes = $state('');
  let preview = $state<MeetingPreview | null>(null);
  let accepted = $state<Record<string, boolean>>({});

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const canRun = $derived(current?.can.includes('run') ?? false);
  const canTake = $derived(current?.can.includes('volunteer') ?? false);
  const item = $derived<MeetingItem | null>(current && current.items.length ? current.items[Math.min(step, current.items.length - 1)] : null);

  async function load() {
    try {
      list = (await api.meetings(group.groupId)).meetings;
      if (current) current = list.find((m) => m.id === current!.id) ?? null;
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Could not load meetings.';
    } finally {
      loading = false;
    }
  }
  onMount(load);
  let seen = untrack(() => refresh);
  $effect(() => {
    if (refresh !== seen) {
      seen = refresh;
      void load();
    }
  });

  async function openSetup() {
    await run(async () => {
      settings = await api.meetingSettings(group.groupId);
      standingText = settings.standing.map((x) => x.title).join('\n');
      chairChore = settings.chairChore;
      const seen = new Map<string, string>();
      try {
        for (const o of (await api.choreOccurrences(group.groupId, 'open')).occurrences) seen.set(o.choreId, o.title);
      } catch {
        // Chores may be off for this person; the chair then stays manual.
      }
      choreChoices = [...seen].map(([id, title]) => ({ id, title }));
      dialog = 'setup';
    }, 'Could not load the meeting setup.');
  }
  const saveSetup = () =>
    run(async () => {
      // Keep the id of an item whose title is unchanged, so a rename is not a new item.
      const old = new Map(settings.standing.map((x) => [x.title, x]));
      const standing = standingText.split('\n').map((t) => t.trim()).filter(Boolean).map((t) => old.get(t) ?? { title: t });
      settings = await api.saveMeetingSettings(group.groupId, { baseRevision: settings.revision, chairChore, standing, changeId: newChangeId() });
      dialog = null;
    }, 'Could not save the meeting setup.');
  const giveStars = () =>
    run(async () => {
      current = await api.awardMeetingStars(group.groupId, current!.id, { member: starWho, amount: starAmount, reason: starWhy.trim(), changeId: newChangeId() });
      starWho = '';
      starWhy = '';
    }, 'Could not give the stars.');
  const setChair = (id: string) =>
    run(async () => { current = await api.updateMeeting(group.groupId, current!.id, { baseRevision: current!.revision, chair: id, changeId: newChangeId() }); }, 'Could not change the chair.');

  async function run(fn: () => Promise<unknown>, fallback: string) {
    busy = true;
    try {
      await fn();
      error = '';
    } catch (e) {
      error = e instanceof ApiError ? e.message : fallback;
    } finally {
      busy = false;
      await load();
    }
  }

  const asInput = (items: MeetingItem[]): MeetingItemInput[] =>
    items.map((i) => ({ id: i.id, title: i.title, text: i.text, notes: i.notes, jobs: i.jobs.map((j) => ({ id: j.id, text: j.text, assignee: j.assignee, due: j.due })) }));

  function open(m: Meeting) {
    current = m;
    step = 0;
    minutes = m.minutes;
    notes = m.items[0]?.notes ?? '';
  }
  function go(n: number) {
    if (!current) return;
    step = Math.max(0, Math.min(current.items.length - 1, n));
    notes = current.items[step]?.notes ?? '';
  }

  const plan = () =>
    run(async () => {
      const m = await api.createMeeting(group.groupId, {
        title: title.trim(), scheduled: when || undefined, changeId: newChangeId(),
        items: topics.split('\n').map((t) => t.trim()).filter(Boolean).map((t) => ({ title: t })),
      });
      dialog = null;
      title = when = topics = '';
      open(m);
    }, 'Could not plan this meeting.');
  const start = () => run(async () => (current = await api.startMeeting(group.groupId, current!.id, newChangeId())), 'Could not start the meeting.');
  const saveNotes = () => {
    if (!current || !item || notes === item.notes) return Promise.resolve();
    const items = asInput(current.items).map((i) => (i.id === item.id ? { ...i, notes } : i));
    return run(async () => (current = await api.updateMeeting(group.groupId, current!.id, { baseRevision: current!.revision, items, changeId: newChangeId() })), 'Could not save the notes.');
  };
  const addJob = () =>
    run(async () => {
      const items = asInput(current!.items).map((i) => (i.id === item!.id ? { ...i, jobs: [...(i.jobs ?? []), { text: jobText.trim(), assignee: jobWho || undefined }] } : i));
      current = await api.updateMeeting(group.groupId, current!.id, { baseRevision: current!.revision, items, changeId: newChangeId() });
      jobText = '';
    }, 'Could not add the job.');
  const take = (jobId: string, on: boolean) => run(async () => (current = await api.volunteerForJob(group.groupId, current!.id, jobId, on, newChangeId())), 'Could not change that job.');
  const saveMinutes = () => {
    if (!current || minutes === current.minutes) return Promise.resolve();
    return run(async () => (current = await api.updateMeeting(group.groupId, current!.id, { baseRevision: current!.revision, minutes, changeId: newChangeId() })), 'Could not save the minutes.');
  };
  async function finish() {
    await saveNotes();
    await saveMinutes();
    await run(async () => {
      preview = await api.previewMeetingEnd(group.groupId, current!.id);
      accepted = Object.fromEntries(preview.planned.filter((p) => !p.done).map((p) => [p.job, true]));
      dialog = 'finish';
    }, 'Could not prepare the summary.');
  }
  const confirm = () =>
    run(async () => {
      current = await api.endMeeting(group.groupId, current!.id, Object.keys(accepted).filter((k) => accepted[k]), newChangeId());
      dialog = null;
    }, 'Could not close the meeting.');
  const remove = () => run(async () => { await api.deleteMeeting(group.groupId, current!.id); current = null; }, 'Could not remove the meeting.');
</script>

<section class="card" aria-labelledby="mt-h">
  {#if current}
    <h2 id="mt-h">{current.title}</h2>
    <p class="hint">{current.state === 'ended' ? 'Finished' : current.state === 'running' ? 'Under way' : current.scheduled ? `Planned for ${current.scheduled}` : 'Planned'}</p>
    {#if current.chair}
      <p class="hint">Chair: {nameOf(current.chair)}</p>
      {#if canRun && current.state === 'planned'}
        <label class="f" for="mt-chair">Change the chair</label>
        <select id="mt-chair" value={current.chair} disabled={busy} onchange={(e) => setChair(e.currentTarget.value)}>
          {#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
        </select>
      {/if}
    {/if}
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if current.items.length === 0}
      <EmptyState what="This meeting has no topics yet." />
    {:else if item}
      <p class="hint">Topic {step + 1} of {current.items.length}</p>
      <h3>{item.title}</h3>
      {#if item.standing}<p class="hint">Every meeting</p>{:else if item.carried}<p class="hint">From the last meeting</p>{/if}
      {#if item.text}<p>{item.text}</p>{/if}
      {#if current.state === 'running' || current.state === 'ended'}
        <label class="f" for="mt-notes">Notes</label>
        <textarea id="mt-notes" rows="3" bind:value={notes} disabled={!canRun || current.state === 'ended'} onblur={saveNotes}></textarea>
      {/if}
      <h4 class="section-label">Jobs</h4>
      {#if item.jobs.length === 0}
        <p class="hint">No jobs for this topic.</p>
      {:else}
        <ul>
          {#each item.jobs as j (j.id)}
            <li>
              {j.text}:
              {#if j.assignee}{nameOf(j.assignee)}{:else}<em>open</em>{/if}
              {#if j.task}<span class="hint">(task made)</span>{/if}
              {#if canTake && !j.task && current.state !== 'ended'}
                {#if !j.assignee}<Button variant="secondary" onclick={() => take(j.id, true)}>I'll do it</Button>{/if}
                {#if j.assignee === group.membershipId}<Button variant="secondary" onclick={() => take(j.id, false)}>Give it up</Button>{/if}
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if canRun && current.state !== 'ended'}
        <Field label="Add a job" bind:value={jobText} />
        <label class="f" for="mt-who">Who</label>
        <select id="mt-who" bind:value={jobWho}>
          <option value="">Open: anyone can take it</option>
          {#each members as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
        </select>
        <Button variant="secondary" disabled={busy || !jobText.trim()} onclick={addJob}>Add job</Button>
      {/if}
      <div class="row">
        <Button variant="secondary" disabled={step === 0} onclick={() => go(step - 1)}>Previous topic</Button>
        <Button variant="secondary" disabled={step >= current.items.length - 1} onclick={() => go(step + 1)}>Next topic</Button>
      </div>
    {/if}
    {#if current.state !== 'planned' && ((current.stars?.length ?? 0) > 0 || canRun)}
      <h4 class="section-label">Stars</h4>
      {#if (current.stars?.length ?? 0) > 0}
        <ul>
          {#each current.stars ?? [] as g (g.member)}<li>{nameOf(g.member)}: {g.amount} {g.amount === 1 ? 'star' : 'stars'} for {g.reason}</li>{/each}
        </ul>
      {/if}
      {#if canRun}
        <p class="hint">Stars are given on purpose, one award for each person. Voting or taking a job never gives stars.</p>
        <label class="f" for="mt-star-who">Who</label>
        <select id="mt-star-who" bind:value={starWho}>
          <option value="">Choose someone</option>
          {#each members.filter((m) => !(current?.stars ?? []).some((g) => g.member === m.membershipId)) as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}
        </select>
        <label class="f" for="mt-star-n">Stars</label>
        <select id="mt-star-n" bind:value={starAmount}>{#each [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] as n}<option value={n}>{n}</option>{/each}</select>
        <Field label="What for" bind:value={starWhy} />
        <Button variant="secondary" disabled={busy || !starWho || !starWhy.trim()} onclick={giveStars}>Give stars</Button>
      {/if}
    {/if}
    <h4 class="section-label">Votes</h4>
    {#key current.id}<Polls {api} {group} hostId={current.id} {members} />{/key}
    {#if current.state === 'ended'}
      <h4 class="section-label">Minutes</h4>
      <p class="minutes">{current.minutes || 'No minutes were written.'}</p>
    {:else if canRun && current.state === 'running'}
      <label class="f" for="mt-min">Minutes</label>
      <textarea id="mt-min" rows="3" bind:value={minutes} onblur={saveMinutes}></textarea>
    {/if}
    <div class="row">
      {#if canRun && current.state === 'planned'}<Button disabled={busy} onclick={start}>Start the meeting</Button>{/if}
      {#if canRun && current.state === 'running'}<Button disabled={busy} onclick={finish}>Finish</Button>{/if}
      <Button variant="secondary" onclick={() => (current = null)}>Back to meetings</Button>
      {#if canRun}<Button variant="secondary" disabled={busy} onclick={remove}>Remove</Button>{/if}
    </div>
  {:else}
    <h2 id="mt-h">Family meetings</h2>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if loading}
      <Skeleton lines={3} />
    {:else if list.length === 0}
      <EmptyState what="No meetings yet. Plan one with a few topics, then click through them together." />
    {:else}
      <ul class="meetings">
        {#each list as m (m.id)}
          <li><button type="button" class="asset" onclick={() => open(m)}><strong>{m.title}</strong> <span class="hint">{m.state === 'ended' ? 'finished' : m.state === 'running' ? 'under way' : m.scheduled || 'planned'}</span></button></li>
        {/each}
      </ul>
    {/if}
    <Button variant="secondary" onclick={() => (dialog = 'plan')}>Plan a meeting</Button>
    <Button variant="secondary" disabled={busy} onclick={openSetup}>Set up</Button>
  {/if}
</section>

{#if dialog === 'plan'}
  <Dialog open title="Plan a meeting" onclose={() => (dialog = null)}>
    <Field label="Title" bind:value={title} required />
    <Field label="Date, if you know it" bind:value={when} type="date" />
    <label class="f" for="mt-topics">Topics, one on each line</label>
    <textarea id="mt-topics" rows="5" bind:value={topics}></textarea>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy || !title.trim()} onclick={plan}>Plan it</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'setup'}
  <Dialog open title="Set up meetings" onclose={() => (dialog = null)}>
    <label class="f" for="mt-standing">Topics for every meeting, one on each line</label>
    <textarea id="mt-standing" rows="4" bind:value={standingText}></textarea>
    <label class="f" for="mt-chore">Chair follows this chore's rotation</label>
    <select id="mt-chore" bind:value={chairChore}>
      <option value="">Whoever plans the meeting</option>
      {#each choreChoices as c (c.id)}<option value={c.id}>{c.title}</option>{/each}
    </select>
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Cancel</Button>
      <Button disabled={busy} onclick={saveSetup}>Save</Button>
    {/snippet}
  </Dialog>
{:else if dialog === 'finish' && preview}
  <Dialog open title="Finish the meeting" onclose={() => (dialog = null)}>
    {#if preview.planned.length === 0}
      <p>No jobs have someone's name on them, so no tasks will be made.</p>
    {:else}
      <p class="hint">Tick the jobs to turn into tasks. Each is made once, even if you press Finish again.</p>
      <ul>
        {#each preview.planned as p (p.job)}
          <li><label class="check"><input type="checkbox" disabled={p.done} bind:checked={accepted[p.job]} /> {p.text}: {nameOf(p.assignee)}{p.done ? ' (already made)' : ''}</label></li>
        {/each}
      </ul>
    {/if}
    {#if preview.unassigned.length}
      <p class="hint">Still open, so no task: {preview.unassigned.map((u) => u.text).join('; ')}.</p>
    {/if}
    {#snippet actions()}
      <Button variant="secondary" onclick={() => (dialog = null)}>Keep going</Button>
      <Button disabled={busy} onclick={confirm}>Close the meeting</Button>
    {/snippet}
  </Dialog>
{/if}

<style>
  h2, h3 { margin: 0; font-size: var(--font-card); }
  h4 { margin: var(--s3) 0 var(--s1); }
  .hint { margin: 0 0 var(--s2); color: var(--c-muted); font-size: var(--font-hint); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0 var(--s3); }
  .meetings { list-style: none; margin: 0 0 var(--s3); padding: 0; display: grid; gap: var(--s2); }
  .asset { font: inherit; width: 100%; text-align: left; min-height: var(--control-min); border: 1px solid var(--c-line); box-shadow: var(--shadow); background: var(--c-surface); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: var(--s2) var(--s3); }
  textarea, select { font: inherit; width: 100%; box-sizing: border-box; }
  .f { display: block; font-weight: 600; margin: var(--s2) 0 var(--s1); }
  .minutes { white-space: pre-wrap; overflow-wrap: anywhere; }
  .check { display: flex; gap: var(--s2); align-items: center; }
</style>
