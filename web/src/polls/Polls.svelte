<script lang="ts">
  // The polls on one host (a board, a post, an event, a planned meal): each shows
  // its question and options, lets the person vote, add an option or close it
  // when the server says they may, and shows results only when the poll's
  // setting lets this person see them. Every permission is the server's.
  import { onMount } from 'svelte';
  import { Api, ApiError, type Calendar, type GroupMembership, type Member, type Poll } from '../api/client';
  import { newChangeId } from '../lib/ids';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Field from '../ui/Field.svelte';
  import { hiddenText, nextChoices, percent, sentText, votersText, whenText, winnerOf } from './polls';

  let { api, group, hostId, hostKind = '', members = [], canAsk = true }: { api: Api; group: { groupId: string }; hostId: string; hostKind?: string; members?: Member[]; canAsk?: boolean } = $props();

  let list = $state<Poll[]>([]);
  let canMake = $state(false);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state('');
  let adding = $state<Record<string, string>>({});

  // Sending a closed poll's result on to the meal plan or a calendar.
  let sending = $state<Poll | null>(null);
  let sendTo = $state<'meal' | 'meal_servings' | 'calendar'>('meal');
  let sendOption = $state('');
  let sendDay = $state('');
  let sendSlot = $state('Dinner');
  let sendCalendar = $state('');
  let sendStart = $state('');
  let sendEnd = $state('');
  let calendars = $state<Calendar[]>([]);
  let sendError = $state('');

  let making = $state(false);
  let question = $state('');
  let options = $state(['', '']);
  let multiple = $state(false);
  let anonymous = $state(false);
  let allowAdd = $state(false);
  let results = $state<'always' | 'after_vote' | 'after_close'>('after_vote');
  let closes = $state('');

  const nameOf = (id: string) => members.find((m) => m.membershipId === id)?.displayName ?? 'Someone';
  const fail = (e: unknown, fallback: string) => (error = e instanceof ApiError ? e.message : fallback);
  const replace = (p: Poll) => (list = list.map((x) => (x.id === p.id ? p : x)));

  async function load() {
    try {
      const r = await api.polls(group.groupId, hostId, hostKind || undefined);
      list = r.polls;
      canMake = r.canMake;
      error = '';
    } catch (e) {
      fail(e, 'Could not load the polls.');
    } finally {
      loaded = true;
    }
  }
  onMount(load);

  async function run(id: string, fn: () => Promise<Poll | void>, fallback: string) {
    busy = id;
    try {
      const p = await fn();
      if (p) replace(p);
      error = '';
    } catch (e) {
      fail(e, fallback);
      await load();
    } finally {
      busy = '';
    }
  }
  const choose = (p: Poll, optionId: string) => run(p.id, () => api.votePoll(group.groupId, p.id, nextChoices(p, p.myChoices, optionId)), 'Could not save your vote.');
  const addOption = (p: Poll) => {
    const text = (adding[p.id] ?? '').trim();
    if (!text) return;
    return run(p.id, async () => {
      const r = await api.addPollOption(group.groupId, p.id, text);
      adding = { ...adding, [p.id]: '' };
      return r;
    }, 'Could not add that option.');
  };
  async function openSend(p: Poll) {
    sending = p;
    sendTo = 'meal';
    sendOption = winnerOf(p) ?? '';
    sendDay = '';
    sendStart = '';
    sendEnd = '';
    sendError = '';
    try {
      calendars = (await api.calendars(group.groupId)).calendars;
      sendCalendar = calendars[0]?.id ?? '';
    } catch {
      calendars = [];
    }
  }

  async function send() {
    const p = sending;
    if (!p) return;
    sendError = '';
    busy = p.id;
    try {
      const body = sendTo === 'meal_servings'
        ? { destination: 'meal_servings' as const }
        : sendTo === 'meal'
        ? { destination: 'meal' as const, day: sendDay, slot: sendSlot }
        : { destination: 'calendar' as const, calendarId: sendCalendar, start: sendStart, end: sendEnd || sendStart, zone: Intl.DateTimeFormat().resolvedOptions().timeZone };
      const updated = await api.sendPollResult(group.groupId, p.id, { ...body, ...(sendOption ? { optionId: sendOption } : {}) });
      list = list.map((x) => (x.id === updated.id ? updated : x));
      sending = null;
    } catch (e) {
      sendError = e instanceof ApiError ? e.message : 'Could not send the result.';
    } finally {
      busy = '';
    }
  }

  const close = (p: Poll) => run(p.id, () => api.closePoll(group.groupId, p.id), 'Could not close the poll.');

  function reset() {
    question = '';
    options = ['', ''];
    multiple = anonymous = allowAdd = false;
    results = 'after_vote';
    closes = '';
  }
  async function make() {
    const opts = options.map((o) => o.trim()).filter(Boolean);
    busy = 'new';
    try {
      const p = await api.createPoll(group.groupId, {
        hostId, ...(hostKind ? { hostKind } : {}), question: question.trim(), options: opts, multiple, anonymous, allowAdd, results,
        ...(closes ? { closes: new Date(closes).toISOString() } : {}), changeId: newChangeId(),
      });
      list = [...list, p];
      making = false;
      reset();
      error = '';
    } catch (e) {
      fail(e, 'Could not make the poll.');
    } finally {
      busy = '';
    }
  }
  const canSave = $derived(question.trim().length > 0 && options.map((o) => o.trim()).filter(Boolean).length >= 2);
</script>

<section class="polls" aria-label="Polls">
  {#if error}<Banner kind="error">{error}</Banner>{/if}
  {#if loaded && list.length === 0 && (!canMake || !canAsk)}
    <!-- nothing to show, and nothing to offer -->
  {:else if loaded}
    {#each list as p (p.id)}
      <article class="poll" aria-label={`Poll: ${p.question}`}>
        <h3>{p.question}</h3>
        <p class="quiet">{whenText(p)}{p.multiple ? ' · Choose as many as you like' : ''}</p>
        <ul>
          {#each p.options as o (o.id)}
            <li class={p.myChoices.includes(o.id) ? 'mine' : ''}>
              <button class="opt" type="button" role={p.multiple ? 'checkbox' : 'radio'} aria-checked={p.myChoices.includes(o.id)} disabled={!p.canVote || busy === p.id} onclick={() => choose(p, o.id)}>
                <span class="mark" aria-hidden="true">{p.myChoices.includes(o.id) ? (p.multiple ? '\u2611' : '\u25C9') : p.multiple ? '\u2610' : '\u25CB'}</span>
                <span class="text">{o.text}</span>
                {#if p.resultsVisible}<span class="count">{o.votes ?? 0} · {percent(o.votes, p.voterCount)}%</span>{/if}
              </button>
              {#if p.resultsVisible}<div class="bar" aria-hidden="true"><span style={`width:${percent(o.votes, p.voterCount)}%`}></span></div>{/if}
              {#if o.voters && o.voters.length > 0}<p class="quiet who">{o.voters.map(nameOf).join(', ')}</p>{/if}
            </li>
          {/each}
        </ul>
        {#if hiddenText(p)}<p class="quiet">{hiddenText(p)}</p>{/if}
        {#if votersText(p)}<p class="quiet">{votersText(p)}</p>{/if}
        {#if p.voted && !p.closed}<p class="quiet">Your vote is in. You can change it until the poll closes.</p>{/if}
        {#if p.allowAdd && p.canVote}
          <form class="add" onsubmit={(e) => { e.preventDefault(); void addOption(p); }}>
            <label for={`add-${p.id}`}>Add an option</label>
            <div class="row">
              <input id={`add-${p.id}`} maxlength="100" bind:value={adding[p.id]} />
              <Button type="submit" variant="secondary" disabled={!(adding[p.id] ?? '').trim()} busy={busy === p.id}>Add</Button>
            </div>
          </form>
        {/if}
        {#if sentText(p.sentTo)}<p class="quiet">{sentText(p.sentTo)}</p>{/if}
        {#if p.closed && p.resultsVisible && p.canClose}<div class="row"><Button variant="secondary" onclick={() => openSend(p)}>Send the result on</Button></div>{/if}
        {#if p.canClose && !p.closed}<div class="row"><Button variant="secondary" busy={busy === p.id} onclick={() => close(p)}>Close poll</Button></div>{/if}
      </article>
    {/each}
    {#if canMake && canAsk}<div class="row"><Button variant="secondary" onclick={() => (making = true)}>Make a poll</Button></div>{/if}
  {/if}
</section>

<Dialog open={sending !== null} title="Send the result on" onclose={() => { sending = null; }}>
  {#if sending}
    <form class="form" onsubmit={(e) => { e.preventDefault(); void send(); }}>
      {#if sendError}<Banner kind="error">{sendError}</Banner>{/if}
      <label for="send-option">Option to send</label>
      <select id="send-option" bind:value={sendOption}>
        {#if !winnerOf(sending)}<option value="">Choose one</option>{/if}
        {#each sending.options as o (o.id)}<option value={o.id}>{o.text}</option>{/each}
      </select>
      <label for="send-to">Send it to</label>
      <select id="send-to" bind:value={sendTo}>
        {#if hostKind === 'meal'}<option value="meal_servings">This meal's servings</option>{/if}
        <option value="meal">The meal plan</option>
        <option value="calendar">A calendar</option>
      </select>
      {#if sendTo === 'meal_servings'}
        <p class="quiet">The number of people who chose the option above becomes the number of servings for this meal. Nothing else about the meal changes.</p>
      {:else if sendTo === 'meal'}
        <label for="send-day">Day</label>
        <input id="send-day" type="date" bind:value={sendDay} required />
        <label for="send-slot">Meal</label>
        <select id="send-slot" bind:value={sendSlot}>
          <option>Breakfast</option>
          <option>Lunch</option>
          <option>Dinner</option>
        </select>
      {:else}
        <label for="send-cal">Calendar</label>
        <select id="send-cal" bind:value={sendCalendar}>
          {#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select>
        <label for="send-start">Starts</label>
        <input id="send-start" type="datetime-local" bind:value={sendStart} required />
        <label for="send-end">Ends (optional)</label>
        <input id="send-end" type="datetime-local" bind:value={sendEnd} />
      {/if}
    </form>
  {/if}
  {#snippet actions()}
    <Button variant="secondary" onclick={() => { sending = null; }}>Cancel</Button>
    <Button busy={sending !== null && busy === sending.id} disabled={!sendOption || (sendTo === 'meal_servings' ? false : sendTo === 'meal' ? !sendDay : !sendCalendar || !sendStart)} onclick={() => void send()}>Send</Button>
  {/snippet}
</Dialog>

<Dialog open={making} title="Make a poll" onclose={() => { making = false; }}>
  <form id="poll-form" onsubmit={(e) => { e.preventDefault(); void make(); }}>
    <Field label="Question" bind:value={question} required />
    {#each options as _, i (i)}
      <Field label={`Option ${i + 1}`} bind:value={options[i]} />
    {/each}
    {#if options.length < 20}<Button variant="secondary" onclick={() => (options = [...options, ''])}>Add another option</Button>{/if}
    <label class="check"><input type="checkbox" bind:checked={multiple} /> People can choose more than one</label>
    <label class="check"><input type="checkbox" bind:checked={anonymous} /> Votes are anonymous</label>
    <label class="check"><input type="checkbox" bind:checked={allowAdd} /> People can add options</label>
    <label for="poll-results">Show results</label>
    <select id="poll-results" bind:value={results}>
      <option value="after_vote">After someone votes</option>
      <option value="always">Always</option>
      <option value="after_close">Only when it closes</option>
    </select>
    <label for="poll-closes">Closes (optional)</label>
    <input id="poll-closes" type="datetime-local" bind:value={closes} />
  </form>
  {#snippet actions()}
    <Button variant="secondary" onclick={() => { making = false; }}>Cancel</Button>
    <Button busy={busy === 'new'} disabled={!canSave} onclick={() => void make()}>Make poll</Button>
  {/snippet}
</Dialog>

<style>
  .polls { display: grid; gap: var(--s3); }
  .poll { display: grid; gap: var(--s2); padding: var(--s4); border: 1px solid var(--c-line); border-radius: var(--r-card); background: var(--c-surface); }
  h3 { margin: 0; font-size: var(--font-body); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  li { display: grid; gap: var(--s1); }
  .opt { display: flex; align-items: center; gap: var(--s2); width: 100%; text-align: left; font: inherit; color: inherit; background: none; border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); min-height: var(--control-min); cursor: pointer; }
  .opt:disabled { cursor: default; }
  li.mine .opt { border-color: var(--c-accent); background: var(--c-accent-soft); }
  .opt:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .mark { font-size: 1.2em; }
  .text { flex: 1; overflow-wrap: anywhere; }
  .count { color: var(--c-muted); font-size: var(--font-hint); white-space: nowrap; }
  .bar { height: 6px; border-radius: 3px; background: var(--c-surface-2); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--c-accent); }
  .quiet { color: var(--c-muted); font-size: var(--font-hint); margin: 0; }
  .who { padding-left: var(--s2); }
  .row { display: flex; gap: var(--s2); align-items: center; flex-wrap: wrap; }
  .add { display: grid; gap: var(--s1); }
  .add input, #poll-form input[type='datetime-local'], #poll-form select { font: inherit; padding: var(--s2); border: 1px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: inherit; }
  .add input { flex: 1; min-width: 0; }
  #poll-form { display: grid; gap: var(--s3); }
  .check { display: flex; gap: var(--s2); align-items: center; font-weight: 400; }
</style>
