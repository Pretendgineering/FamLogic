<script lang="ts">
  // The page a guest opens from a link: no account, nothing else of the
  // family's. It shows what the organiser chose, takes an answer, and offers
  // the event for the guest's own calendar.
  import { onMount } from 'svelte';
  import { Api, ApiError, type GuestPage } from '../api/client';
  import { whenText } from '../lib/guest';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import Skeleton from '../ui/Skeleton.svelte';

  let { api, secret }: { api: Api; secret: string } = $props();

  type Choice = 'attending' | 'maybe' | 'not_attending';
  let page = $state<GuestPage | null>(null);
  let gone = $state(false);
  let error = $state('');
  let busy = $state(false);
  let saved = $state(false);
  let choice = $state<Choice | ''>('');
  let extra = $state(0);
  let answer = $state('');

  function take(p: GuestPage) {
    page = p;
    choice = (p.response as Choice) || '';
    extra = p.extra;
    answer = p.answer;
  }

  onMount(async () => {
    try {
      take(await api.guestPage(secret));
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) gone = true;
      else error = e instanceof ApiError ? e.message : 'Could not open this invitation.';
    }
  });

  async function send(e?: Event) {
    e?.preventDefault();
    if (!choice) return;
    busy = true;
    error = '';
    saved = false;
    try {
      take(await api.answerGuest(secret, { response: choice, extra: choice === 'not_attending' ? 0 : extra, answer: answer.trim() || undefined }));
      saved = true;
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) gone = true;
      else error = err instanceof ApiError ? err.message : 'Could not send your answer.';
    } finally {
      busy = false;
    }
  }

  const labels: Record<Choice, string> = { attending: 'Yes, I will be there', maybe: 'Maybe', not_attending: 'No, I cannot come' };
</script>

{#if gone}
  <Card title="This invitation is not available">
    <p>The link may have expired, been stopped, or the event may have been removed. Ask whoever invited you for a new one.</p>
  </Card>
{:else if !page}
  {#if error}<Banner kind="error">{error}</Banner>{:else}<Skeleton lines={4} />{/if}
{:else}
  <Card title={page.title}>
    <p class="when">{whenText(page.start, page.end, page.zone, page.allDay)}</p>
    {#if page.recurring}<p class="quiet">This repeats. The next date is shown.</p>{/if}
    {#if page.place}<p><strong>Where</strong><br />{page.place}</p>{/if}
    {#if page.notes}<p class="notes">{page.notes}</p>{/if}
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if saved}<Banner kind="success">Your answer is saved. You can change it until {new Date(page.expiresAt).toLocaleDateString()}.</Banner>{/if}
    <form onsubmit={send}>
      <fieldset>
        <legend>Will you come?</legend>
        {#each Object.keys(labels) as c}
          <label class="opt"><input type="radio" name="answer" value={c} bind:group={choice} /> {labels[c as Choice]}</label>
        {/each}
      </fieldset>
      {#if page.extraMax > 0 && choice && choice !== 'not_attending'}
        <label class="f">How many more are you bringing?
          <select bind:value={extra}>
            {#each Array.from({ length: page.extraMax + 1 }, (_, i) => i) as n}<option value={n}>{n}</option>{/each}
          </select>
        </label>
      {/if}
      {#if page.ask}
        <label class="f">{page.ask}<textarea bind:value={answer} rows="3" maxlength="500"></textarea></label>
      {/if}
      <Button onclick={() => send()} {busy} disabled={!choice}>Send my answer</Button>
    </form>
    <p><a href={`/v1/guest/${encodeURIComponent(secret)}/ics`} download="event.ics">Add to my calendar</a></p>
  </Card>
{/if}

<style>
  .when {
    font-size: var(--font-lead, 1.1rem);
    margin: 0 0 var(--s3);
  }
  .quiet {
    color: var(--c-muted);
    font-size: var(--font-hint);
  }
  .notes {
    white-space: pre-wrap;
  }
  form {
    display: flex;
    flex-direction: column;
    gap: var(--s3);
    margin: var(--s3) 0;
  }
  fieldset {
    border: 0;
    padding: 0;
    margin: 0;
    display: grid;
    gap: var(--s2);
  }
  legend {
    font-weight: 600;
    margin-bottom: var(--s2);
  }
  .opt {
    display: flex;
    align-items: center;
    gap: var(--s2);
    min-height: var(--control-min);
  }
  .f {
    display: flex;
    flex-direction: column;
    gap: var(--s1);
  }
  select,
  textarea {
    font: inherit;
    padding: var(--s2) var(--s3);
    border: 1px solid var(--c-line);
    border-radius: var(--r-field);
    background: var(--c-surface);
    color: var(--c-text);
  }
</style>
