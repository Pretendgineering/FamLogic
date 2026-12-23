<script lang="ts">
  // Chat: the group channel, direct conversations and private ones. Supervision is shown to everyone in a
  // conversation. A guardian who reads through supervision cannot write.
  import { onMount } from 'svelte';
  import { Api, ApiError, type ChatConversation, type ChatMessage, type ChatSupervision, type GroupMembership, type Member } from '../api/client';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import { conversationName, sealedStatement, sentAt, supervisedLine } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let members = $state<Member[]>([]);
  let conversations = $state<ChatConversation[]>([]);
  let openId = $state('');
  let messages = $state<ChatMessage[]>([]);
  let text = $state('');
  let withIds = $state<string[]>([]);
  let title = $state('');
  let sup = $state<ChatSupervision | null>(null);
  let contactWho = $state('');
  let contactWith = $state('');
  let busy = $state('');
  let note = $state('');
  let error = $state('');

  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));
  const current = $derived(conversations.find((c) => c.id === openId));

  async function loadMessages() {
    if (!openId) return;
    try {
      messages = (await api.chatMessages(group.groupId, openId)).messages.slice().reverse();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not load.';
    }
  }

  async function load() {
    try {
      const [m, c, s] = await Promise.all([api.members(group.groupId), api.chatConversations(group.groupId), api.chatSupervision(group.groupId)]);
      members = m.members;
      conversations = c.conversations;
      sup = s;
      if (!openId && c.conversations.length > 0) openId = c.conversations[0].id;
      await loadMessages();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not load.';
    }
  }
  onMount(() => void load());
  $effect(() => {
    void refresh;
    void load();
  });

  async function act(key: string, fn: () => Promise<unknown>, done: string) {
    busy = key;
    error = '';
    note = '';
    try {
      await fn();
      if (done) note = done;
      await load();
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'That did not work.';
    } finally {
      busy = '';
    }
  }

  async function openConversation(id: string) {
    openId = id;
    await loadMessages();
  }

  const send = () =>
    act('send', async () => {
      await api.sendChat(group.groupId, openId, text);
      text = '';
    }, '');
  const start = () =>
    act('start', async () => {
      const c = await api.startChat(group.groupId, withIds, title.trim());
      openId = c.id;
      withIds = [];
      title = '';
    }, 'Started.');
  const supervisedNow = (id: string) => (sup?.mine ?? []).some((i) => i.supervised.membershipId === id && i.endAt === '');
</script>

<Card title="Chat">
  <div class="stack">
    <p class="quiet">{sealedStatement}</p>
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}
    {#if sup && sup.of.length > 0}
      <Banner kind="info">{sup.of.map((i) => i.guardian.name).join(' and ')} can read your messages sent while Chat Supervision is on.</Banner>
    {/if}
    <nav aria-label="Conversations">
      <ul class="plain">
        {#each conversations as c (c.id)}
          <li>
            <button type="button" class="conv" aria-current={c.id === openId ? 'true' : undefined} onclick={() => void openConversation(c.id)}>
              {conversationName(c, group.membershipId)}{c.supervised ? ' (supervised)' : ''}{c.viaSupervision ? ' (read only)' : ''}
            </button>
          </li>
        {/each}
      </ul>
    </nav>
  </div>
</Card>

{#if current}
  <Card title={conversationName(current, group.membershipId)}>
    <div class="stack">
      {#if supervisedLine(current)}<Banner kind="info">{supervisedLine(current)}</Banner>{/if}
      {#if messages.length === 0}<p class="quiet">No messages you can read yet.</p>{/if}
      <ul class="plain log" aria-label="Messages">
        {#each messages as m (m.id)}
          <li class={m.kind === 'system' ? 'system' : m.mine ? 'mine' : ''}>
            {#if m.kind === 'system'}<em>{m.text}</em>{:else}<strong>{m.mine ? 'You' : m.sender}</strong>: {m.text}{/if}
            <span class="quiet"> {sentAt(m.sentAt)}</span>
          </li>
        {/each}
      </ul>
      {#if !current.viaSupervision}
        <label class="f">Message <textarea rows="2" maxlength="4000" bind:value={text}></textarea></label>
        <div class="acts"><Button busy={busy === 'send'} onclick={() => void send()}>Send</Button></div>
      {/if}
    </div>
  </Card>
{/if}

<Card title="Start a conversation">
  <div class="stack">
    <fieldset>
      <legend>Who to talk with</legend>
      {#each others as m (m.membershipId)}
        <label class="check"><input type="checkbox" checked={withIds.includes(m.membershipId)} onchange={(e) => (withIds = e.currentTarget.checked ? [...withIds, m.membershipId] : withIds.filter((x) => x !== m.membershipId))} /> {m.displayName}</label>
      {/each}
    </fieldset>
    {#if withIds.length > 1}<label class="f">Name for the conversation <input bind:value={title} maxlength="60" /></label>{/if}
    <div class="acts"><Button busy={busy === 'start'} onclick={() => void start()}>Start</Button></div>
  </div>
</Card>

{#if sup && group.isGroupAdmin}
  <Card title="Chat Supervision">
    <div class="stack">
      <p class="quiet">For a child you are a guardian of. Turning it on lets you read only messages sent from then on, never earlier ones, and everyone in their conversations is told. Turning it off is announced too.</p>
      {#each others as m (m.membershipId)}
        <div class="acts">
          <span>{m.displayName}</span>
          <Button variant="secondary" busy={busy === `s${m.membershipId}`} onclick={() => void act(`s${m.membershipId}`, () => api.setChatSupervision(group.groupId, m.membershipId, !supervisedNow(m.membershipId)), supervisedNow(m.membershipId) ? 'Supervision is off.' : 'Supervision is on.')}>
            {supervisedNow(m.membershipId) ? 'Turn off for ' + m.displayName : 'Turn on for ' + m.displayName}
          </Button>
        </div>
      {/each}
      <h3>Approved contacts</h3>
      <p class="quiet">A child can only message approved contacts, and nobody can start a conversation with them until you approve.</p>
      <label class="f">Child <select bind:value={contactWho}><option value="">Choose</option>{#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select></label>
      <label class="f">Approve <select bind:value={contactWith}><option value="">Choose</option>{#each others as m (m.membershipId)}<option value={m.membershipId}>{m.displayName}</option>{/each}</select></label>
      <div class="acts"><Button variant="secondary" busy={busy === 'ok'} onclick={() => void act('ok', () => api.setChatContact(group.groupId, contactWho, contactWith, true), 'Approved.')}>Approve this contact</Button></div>
    </div>
  </Card>
{/if}

<style>
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f textarea, .f input, .f select { min-width: 0; font: inherit; min-height: var(--control-min); }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; align-items: center; }
  .conv { min-height: var(--control-min); width: 100%; text-align: start; font: inherit; border: 1px solid var(--c-line); border-radius: var(--r-field); background: var(--c-surface); color: var(--c-text); padding: var(--s2) var(--s3); cursor: pointer; }
  .conv[aria-current='true'] { border-color: var(--c-accent); font-weight: bold; }
  .log li { padding: var(--s1) 0; overflow-wrap: anywhere; }
  .system { color: var(--c-muted); }
</style>
