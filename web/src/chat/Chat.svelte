<script lang="ts">
  // Chat: the group channel, direct conversations and private ones. Supervision is shown to everyone in a
  // conversation. A guardian who reads through supervision cannot write.
  import { onMount } from 'svelte';
  import { Api, ApiError, type ChatConversation, type ChatMessage, type ChatPin, type ChatReport, type ChatScheduled, type ChatReview, type ChatSupervision, type GroupMembership, type Member } from '../api/client';
  import Polls from '../polls/Polls.svelte';
  import { newChangeId } from '../lib/ids';
  import QuickAdd from '../quickadd/QuickAdd.svelte';
  import Banner from '../ui/Banner.svelte';
  import Button from '../ui/Button.svelte';
  import Card from '../ui/Card.svelte';
  import { clock, isVoice, maxVoiceSeconds, voiceExplainer, repeatChoices, repeatExplainer, repeatLabel, addPeopleExplainer, attachmentExplainer, settingsExplainer, windowLabel, attachmentLimit, canDeleteForEveryoneNow, canEditNow, conversationName, deleteForEveryoneWarning, deleteForMeWarning, deletedPlaceholder, noReviewerLine, reactionChoices, reportExplainer, reportStateLine, sealedStatement, isoToLocal, scheduleExplainer, scheduledStateLine, sentAt, sizeLabel, whenToIso, supervisedLine, unreadLabel } from './words';

  let { api, group, refresh = 0 }: { api: Api; group: GroupMembership; refresh?: number } = $props();

  let members = $state<Member[]>([]);
  let conversations = $state<ChatConversation[]>([]);
  let openId = $state('');
  let messages = $state<ChatMessage[]>([]);
  let text = $state('');
  let picked = $state<File[]>([]);
  let asking = $state(false);
  let pollQuestion = $state('');
  let pollOptions = $state(['', '']);
  let pollMultiple = $state(false);
  let pollAnonymous = $state(false);
  let pollAllowAdd = $state(false);
  let pollResults = $state<'always' | 'after_vote' | 'after_close'>('after_vote');
  let supervisedPolls = $state<{ messageId: string; sentAt: string; poll: { id: string; question: string; closed: boolean; resultsVisible: boolean; anonymous: boolean; options: { id: string; text: string; votes?: number }[] } }[]>([]);
  let makeOpen = $state(false);
  let makeText = $state('');
  let recording = $state(false);
  let recSeconds = $state(0);
  let recUrl = $state('');
  let recorder: MediaRecorder | null = null;
  let recTimer: ReturnType<typeof setInterval> | undefined;
  let playing = $state<Record<string, string>>({});
  const canRecord = typeof navigator !== 'undefined' && !!navigator.mediaDevices?.getUserMedia && typeof MediaRecorder !== 'undefined';
  let withIds = $state<string[]>([]);
  let title = $state('');
  let sup = $state<ChatSupervision | null>(null);
  let contactWho = $state('');
  let contactWith = $state('');
  let busy = $state('');
  let editing = $state('');
  let editText = $state('');
  let deleting = $state('');
  let versionsOf = $state<Record<string, { text: string; replacedAt: string }[]>>({});
  let now = $state(Date.now());
  let reporting = $state('');
  let reportNote = $state('');
  let reason = $state('');
  let reports = $state<ChatReport[]>([]);
  let pins = $state<ChatPin[]>([]);
  let windows = $state({ editMinutes: 30, deleteMinutes: 1440 });
  let editMin = $state('30');
  let deleteMin = $state('1440');
  let fileKinds = $state<{ membershipId: string; name: string; images: boolean; pdfs: boolean; voice?: boolean }[]>([]);
  let adding = $state(false);
  let addIds = $state<string[]>([]);
  let later = $state('');
  let scheduled = $state<ChatScheduled[]>([]);
  let editingSched = $state('');
  let schedText = $state('');
  let repeat = $state('');
  let repeatUntil = $state('');
  let schedRepeat = $state('');
  let schedWhen = $state('');
  let pinning = $state('');
  let pinDays = $state('');
  let review = $state<ChatReview | null>(null);
  let canModerate = $state(false);
  let moderators = $state<{ membershipId: string; name: string }[]>([]);
  let blocked = $state<{ membershipId: string; name: string }[]>([]);
  let note = $state('');
  let error = $state('');

  const others = $derived(members.filter((m) => m.membershipId !== group.membershipId));
  const current = $derived(conversations.find((c) => c.id === openId));

  async function loadSupervisedPolls() {
    supervisedPolls = [];
    if (!openId || !current?.viaSupervision) return;
    try {
      supervisedPolls = (await api.supervisedChatPolls(group.groupId, openId)).polls;
    } catch {
      supervisedPolls = [];
    }
  }

  async function loadMessages() {
    if (!openId) return;
    void loadSupervisedPolls();
    try {
      messages = (await api.chatMessages(group.groupId, openId)).messages.slice().reverse();
      pins = (await api.chatPins(group.groupId, openId).catch(() => ({ pins: [] }))).pins;
      now = Date.now();
      const here = conversations.find((c) => c.id === openId);
      if (here && !here.viaSupervision && (here.unread ?? 0) > 0) {
        await api.markChatRead(group.groupId, openId);
        here.unread = 0;
      }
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
      windows = await api.chatSettings(group.groupId).catch(() => windows);
      editMin = String(windows.editMinutes);
      deleteMin = String(windows.deleteMinutes);
      fileKinds = group.isGroupAdmin ? (await api.chatFileKinds(group.groupId).catch(() => ({ members: [] }))).members : [];
      scheduled = (await api.chatScheduled(group.groupId).catch(() => ({ scheduled: [] }))).scheduled;
      blocked = (await api.chatBlocks(group.groupId).catch(() => ({ blocked: [] }))).blocked;
      moderators = (await api.chatModerators(group.groupId).catch(() => ({ moderators: [] }))).moderators;
      const mine = await api.chatReports(group.groupId).catch(() => null);
      canModerate = mine !== null;
      reports = mine?.reports ?? [];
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

  const saveEdit = (id: string) =>
    act(`e${id}`, async () => {
      await api.editChat(group.groupId, id, editText);
      editing = '';
      delete versionsOf[id];
    }, 'Edited.');
  const remove = (id: string, who: 'me' | 'everyone') =>
    act(`d${id}`, async () => {
      await api.deleteChat(group.groupId, id, who);
      deleting = '';
    }, who === 'me' ? 'Hidden from your view.' : 'Deleted for everyone.');
  const react = (m: ChatMessage, emoji: string) => act(`r${m.id}`, () => api.reactChat(group.groupId, m.id, emoji, !(m.reactions ?? []).some((r) => r.emoji === emoji && r.mine)), '');
  const showVersions = (id: string) =>
    act(`v${id}`, async () => {
      versionsOf[id] = (await api.chatVersions(group.groupId, id)).versions;
    }, '');
  const blockPerson = (id: string, name: string) =>
    act(`b${id}`, async () => {
      await api.setChatBlock(group.groupId, id, true);
    }, `${name} is blocked. You will not see what they send you, and they are not told.`);
  const openFile = (messageId: string, at: { id: string; contentType: string }) =>
    act(`f${at.id}`, async () => {
      const blob = await api.chatAttachment(group.groupId, messageId, at.id);
      window.open(URL.createObjectURL(blob), '_blank', 'noopener');
    }, '');
  const pin = (id: string, shared: boolean) =>
    act(`pin${id}${shared}`, async () => {
      const days = Number.parseInt(pinDays, 10);
      await api.pinChat(group.groupId, id, shared, days > 0 ? new Date(Date.now() + days * 86400000).toISOString() : undefined);
      pinning = '';
      pinDays = '';
    }, shared ? 'Pinned for everyone in this conversation.' : 'Pinned for you.');
  const sendReport = (id: string) =>
    act(`p${id}`, async () => {
      const r = await api.reportChat(group.groupId, id, reason);
      reporting = '';
      reason = '';
      reportNote = r.reviewers === 0 ? noReviewerLine(r.talkTo ?? []) : 'Reported. Only the people chosen to review reports will see it.';
    }, '');
  const openReview = (id: string) =>
    act(`o${id}`, async () => {
      review = await api.reviewChat(group.groupId, id);
    }, '');
  const resolve = (id: string, remove: boolean) =>
    act(`x${id}`, async () => {
      await api.resolveChat(group.groupId, id, remove);
      review = null;
    }, remove ? 'Removed for everyone.' : 'Report dismissed.');
  const schedule = () =>
    act('schedule', async () => {
      const at = whenToIso(later);
      if (!at) throw new ApiError('Choose the date and time to send it.', 400);
      if (repeat !== '' && picked.length > 0) throw new ApiError('A repeating message cannot carry files. Remove the files or send it once.', 400);
      const until = repeat !== '' ? whenToIso(repeatUntil) : '';
      const ids: string[] = [];
      for (const f of picked) ids.push((await api.uploadBlob(group.groupId, 'chat', f)).id);
      await api.scheduleChat(group.groupId, openId, text, at, { ...(ids.length > 0 ? { attachmentIds: ids } : {}), ...(repeat !== '' ? { repeat } : {}), ...(until ? { repeatUntil: until } : {}) });
      text = '';
      later = '';
      repeat = '';
      repeatUntil = '';
      picked = [];
    }, 'Scheduled. You can change or cancel it under Scheduled messages.');
  const saveSched = (id: string) =>
    act(`es${id}`, async () => {
      const at = whenToIso(schedWhen);
      if (!at) throw new ApiError('Choose the date and time to send it.', 400);
      await api.editScheduledChat(group.groupId, id, schedText, at, schedRepeat !== '' ? { repeat: schedRepeat } : {});
      editingSched = '';
    }, 'Saved.');
  const addPeople = () =>
    act('add', async () => {
      const c = await api.addChatPeople(group.groupId, openId, addIds);
      openId = c.id;
      adding = false;
      addIds = [];
    }, 'Added. A notice tells everyone in the conversation.');
  const leave = () =>
    act('leave', async () => {
      await api.leaveChat(group.groupId, openId);
      openId = '';
    }, 'You left the conversation.');
  // Turn a message, or the part of it that is selected, into a task or an event. Only that text goes into the
  // starting line; the person reads the preview and decides. Nothing links the new item back to the conversation.
  const makeFrom = (m: ChatMessage) => {
    const picked = (typeof window !== 'undefined' ? window.getSelection()?.toString().trim() : '') ?? '';
    makeText = picked !== '' && m.text.includes(picked) ? picked : m.text;
    makeOpen = true;
  };
  const askPoll = () =>
    act('ask', async () => {
      const options = pollOptions.map((o) => o.trim()).filter((o) => o !== '');
      await api.askChatPoll(group.groupId, openId, { question: pollQuestion.trim(), options, multiple: pollMultiple, anonymous: pollAnonymous, allowAdd: pollAllowAdd, results: pollResults, changeId: newChangeId() });
      pollQuestion = '';
      pollOptions = ['', ''];
      pollMultiple = pollAnonymous = pollAllowAdd = false;
      asking = false;
    }, 'Poll asked. Only the people in this conversation now can see it.');
  const stopTimer = () => {
    if (recTimer) clearInterval(recTimer);
    recTimer = undefined;
  };
  const startRecording = async () => {
    error = '';
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const chunks: Blob[] = [];
      const r = new MediaRecorder(stream);
      r.ondataavailable = (e) => { if (e.data.size > 0) chunks.push(e.data); };
      r.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        stopTimer();
        recording = false;
        const type = r.mimeType || 'audio/webm';
        const ext = type.includes('ogg') ? 'ogg' : type.includes('mp4') ? 'm4a' : 'webm';
        const file = new File(chunks, `Voice message.${ext}`, { type });
        picked = [file];
        if (recUrl) URL.revokeObjectURL(recUrl);
        recUrl = URL.createObjectURL(file);
      };
      recorder = r;
      recSeconds = 0;
      recording = true;
      r.start();
      recTimer = setInterval(() => {
        recSeconds += 1;
        if (recSeconds >= maxVoiceSeconds) recorder?.stop();
      }, 1000);
    } catch {
      recording = false;
      error = 'The microphone could not be used. Allow microphone access for this page and try again.';
    }
  };
  const stopRecording = () => recorder?.stop();
  const discardRecording = () => {
    if (recUrl) URL.revokeObjectURL(recUrl);
    recUrl = '';
    picked = [];
  };
  const playVoice = (messageId: string, at: { id: string }) =>
    act(`f${at.id}`, async () => {
      const blob = await api.chatAttachment(group.groupId, messageId, at.id);
      playing = { ...playing, [at.id]: URL.createObjectURL(blob) };
    }, '');
  const send = () =>
    act('send', async () => {
      const ids: string[] = [];
      for (const f of picked) ids.push((await api.uploadBlob(group.groupId, 'chat', f)).id);
      await api.sendChat(group.groupId, openId, text, ids);
      text = '';
      picked = [];
      if (recUrl) URL.revokeObjectURL(recUrl);
      recUrl = '';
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

<div class="two">
  <div class="side">
<Card title="Chat">
  <div class="stack">
    {#if error}<Banner kind="error">{error}</Banner>{/if}
    {#if note}<Banner kind="info">{note}</Banner>{/if}
    {#if reportNote}<Banner kind="info">{reportNote}</Banner>{/if}
    {#if sup && sup.of.length > 0}
      <Banner kind="info">{sup.of.map((i) => i.guardian.name).join(' and ')} can read your messages sent while Chat Supervision is on.</Banner>
    {/if}
    <nav aria-label="Conversations">
      <ul class="plain">
        {#each conversations as c (c.id)}
          <li>
            <button type="button" class="conv" aria-current={c.id === openId ? 'true' : undefined} onclick={() => void openConversation(c.id)}>
              {conversationName(c, group.membershipId)}{c.supervised ? ' (supervised)' : ''}{c.viaSupervision ? ' (read only)' : ''}{unreadLabel(c.unread ?? 0)}
            </button>
          </li>
        {/each}
      </ul>
    </nav>
    <p class="quiet">{sealedStatement}</p>
  </div>
</Card>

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
  </div>
  <div class="main">
{#if current}
  <Card title={conversationName(current, group.membershipId)}>
    <div class="stack">
      {#if supervisedLine(current)}<Banner kind="info">{supervisedLine(current)}</Banner>{/if}
      {#if messages.length === 0}<p class="quiet">No messages you can read yet.</p>{/if}
      {#if current.kind !== 'channel' && !current.viaSupervision}
        <div class="acts">
          <Button variant="secondary" onclick={() => (adding = !adding)}>Add people</Button>
          {#if current.kind === 'multi'}<Button variant="secondary" busy={busy === 'leave'} onclick={() => void leave()}>Leave conversation</Button>{/if}
        </div>
        {#if current.canRemove}
          <div class="stack" role="group" aria-label="Remove someone">
            <p class="quiet">You started this conversation, so you can remove someone. A notice tells everyone. They see nothing sent after that. Chat Supervision of a child is not changed by it.</p>
            {#each current.participants.filter((p) => p.membershipId !== group.membershipId) as p (p.membershipId)}
              <div class="acts"><span>{p.name}</span><Button variant="secondary" busy={busy === `rm${p.membershipId}`} onclick={() => void act(`rm${p.membershipId}`, () => api.removeChatPerson(group.groupId, openId, p.membershipId), `${p.name} was removed. A notice tells everyone.`)}>Remove {p.name}</Button></div>
            {/each}
          </div>
        {/if}
        {#if adding}
          <fieldset class="stack">
            <legend>Add to this conversation</legend>
            <p class="quiet">{addPeopleExplainer}</p>
            {#each others.filter((m) => !current.participants.some((p) => p.membershipId === m.membershipId)) as m (m.membershipId)}
              <label class="check"><input type="checkbox" checked={addIds.includes(m.membershipId)} onchange={(e) => { addIds = e.currentTarget.checked ? [...addIds, m.membershipId] : addIds.filter((x) => x !== m.membershipId); }} /> {m.displayName}</label>
            {/each}
            <div class="acts"><Button busy={busy === 'add'} disabled={addIds.length === 0} onclick={() => void addPeople()}>Add</Button><Button variant="secondary" onclick={() => (adding = false)}>Cancel</Button></div>
          </fieldset>
        {/if}
      {/if}
      {#if pins.length > 0}
        <section aria-label="Pinned messages" class="stack">
          <h3>Pinned</h3>
          <ul class="plain">
            {#each pins as p (p.id)}
              <li class="acts"><span>{p.shared ? 'For everyone' : 'Only you'} · {p.message.sender}: {p.message.text || 'Files'}{p.expiresAt ? ` · until ${sentAt(p.expiresAt)}` : ''}</span><Button variant="secondary" busy={busy === `u${p.id}`} onclick={() => void act(`u${p.id}`, () => api.unpinChat(group.groupId, p.id), 'Unpinned.')}>Unpin</Button></li>
            {/each}
          </ul>
        </section>
      {/if}
      <ul class="plain log" aria-label="Messages">
        {#each messages as m (m.id)}
          <li class={m.kind === 'system' ? 'system' : m.mine ? 'mine' : ''}>
            {#if m.kind === 'system'}<em>{m.text}</em>
            {:else if m.deleted}<em class="quiet">{deletedPlaceholder}</em>
            {:else}<strong>{m.mine ? 'You' : m.sender}</strong>: {m.text}{#if m.edited} <span class="quiet">(Edited)</span>{/if}{/if}
            <span class="quiet"> {sentAt(m.sentAt)}</span>
            {#if m.kind !== 'system' && !m.deleted}
              {#if (m.reactions ?? []).length > 0}
                <span class="reacts">
                  {#each m.reactions ?? [] as r (r.emoji)}
                    <button type="button" class="chip" aria-pressed={r.mine} aria-label={`${r.emoji} from ${r.count} ${r.count === 1 ? 'person' : 'people'}${r.mine ? ', including you' : ''}`} disabled={current.viaSupervision} onclick={() => void react(m, r.emoji)}>{r.emoji} {r.count}</button>
                  {/each}
                </span>
              {/if}
              {#if !current.viaSupervision}
                <span class="acts tight">
                  {#each reactionChoices as c (c.emoji)}
                    <button type="button" class="chip" aria-label={`React with ${c.label}`} onclick={() => void react(m, c.emoji)}>{c.emoji}</button>
                  {/each}
                  {#if canEditNow(m, now, windows.editMinutes * 60000)}<Button variant="secondary" onclick={() => { editing = m.id; editText = m.text; deleting = ''; }}>Edit</Button>{/if}
                  <Button variant="secondary" onclick={() => { deleting = m.id; editing = ''; }}>Delete</Button>
                  {#if !m.mine}<Button variant="secondary" onclick={() => { reporting = m.id; reason = ''; deleting = ''; editing = ''; }}>Report</Button>{/if}
                  {#if !m.deleted}<Button variant="secondary" onclick={() => { pinning = pinning === m.id ? '' : m.id; pinDays = ''; }}>Pin</Button>{/if}
                  {#if !m.deleted && m.text.trim() !== '' && !current.viaSupervision}<Button variant="secondary" onclick={() => makeFrom(m)}>Make a task or event</Button>{/if}
                  {#if !m.mine && m.senderId}<Button variant="secondary" busy={busy === `b${m.senderId}`} onclick={() => void blockPerson(m.senderId, m.sender)}>Block {m.sender}</Button>{/if}
                </span>
              {/if}
              {#if m.kind === 'poll' && !m.deleted && !current.viaSupervision}
                <Polls {api} group={{ groupId: group.groupId }} hostId={m.id} hostKind="chat" {members} canAsk={false} />
              {/if}
              {#if m.attachments && m.attachments.length > 0}
                <ul class="plain" aria-label="Files on this message">
                  {#each m.attachments as at (at.id)}
                    {#if isVoice(at.contentType)}
                      <li>
                        {#if playing[at.id]}
                          <audio controls autoplay src={playing[at.id]} aria-label={`Voice message from ${m.sender}`}></audio>
                        {:else}
                          <Button variant="secondary" busy={busy === `f${at.id}`} onclick={() => void playVoice(m.id, at)}>Play voice message from {m.mine ? 'you' : m.sender} ({sizeLabel(at.size)})</Button>
                        {/if}
                      </li>
                    {:else}
                      <li><Button variant="secondary" busy={busy === `f${at.id}`} onclick={() => void openFile(m.id, at)}>Open {at.name || 'file'} ({sizeLabel(at.size)})</Button></li>
                    {/if}
                  {/each}
                </ul>
              {/if}
              {#if pinning === m.id}
                <div class="stack" role="group" aria-label="Pin this message">
                  <label class="f">Keep it pinned for how many days (leave empty for no end) <input type="number" min="1" max="365" bind:value={pinDays} /></label>
                  <div class="acts">
                    <Button busy={busy === `pin${m.id}false`} onclick={() => void pin(m.id, false)}>Pin for me</Button>
                    <Button busy={busy === `pin${m.id}true`} onclick={() => void pin(m.id, true)}>Pin for everyone</Button>
                    <Button variant="secondary" onclick={() => (pinning = '')}>Cancel</Button>
                  </div>
                </div>
              {/if}
              {#if m.edited}
                <Button variant="secondary" busy={busy === `v${m.id}`} onclick={() => void showVersions(m.id)}>Show earlier versions</Button>
                {#if versionsOf[m.id]}
                  <ul class="plain sub" aria-label="Earlier versions">
                    {#each versionsOf[m.id] as v (v.replacedAt)}<li>{v.text} <span class="quiet">replaced {sentAt(v.replacedAt)}</span></li>{/each}
                  </ul>
                {/if}
              {/if}
              {#if editing === m.id}
                <label class="f">Edit message <textarea rows="2" maxlength="4000" bind:value={editText}></textarea></label>
                <div class="acts"><Button busy={busy === `e${m.id}`} onclick={() => void saveEdit(m.id)}>Save</Button><Button variant="secondary" onclick={() => (editing = '')}>Cancel</Button></div>
              {/if}
              {#if reporting === m.id}
                <div class="stack" role="group" aria-label="Report this message">
                  <p>{reportExplainer(moderators.map((p) => p.name))}</p>
                  <label class="f">Why are you reporting it <textarea rows="2" maxlength="500" bind:value={reason}></textarea></label>
                  <div class="acts"><Button busy={busy === `p${m.id}`} onclick={() => void sendReport(m.id)}>Send report</Button><Button variant="secondary" onclick={() => (reporting = '')}>Cancel</Button></div>
                </div>
              {/if}
              {#if deleting === m.id}
                <div class="stack" role="group" aria-label="Delete this message">
                  <p>{deleteForMeWarning}</p>
                  {#if canDeleteForEveryoneNow(m, now, windows.deleteMinutes * 60000)}<p>{deleteForEveryoneWarning}</p>{/if}
                  <div class="acts">
                    <Button variant="secondary" busy={busy === `d${m.id}`} onclick={() => void remove(m.id, 'me')}>Delete for me</Button>
                    {#if canDeleteForEveryoneNow(m, now, windows.deleteMinutes * 60000)}<Button busy={busy === `d${m.id}`} onclick={() => void remove(m.id, 'everyone')}>Delete for everyone</Button>{/if}
                    <Button variant="secondary" onclick={() => (deleting = '')}>Cancel</Button>
                  </div>
                </div>
              {/if}
            {/if}
          </li>
        {/each}
      </ul>
      {#if !current.viaSupervision}
        <label class="f">Message <textarea rows="2" maxlength="4000" bind:value={text}></textarea></label>
        <label class="f">Add pictures or PDFs <input type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp,application/pdf" onchange={(e) => { picked = Array.from(e.currentTarget.files ?? []).slice(0, attachmentLimit); }} /></label>
        <p class="quiet">{attachmentExplainer}</p>
        {#if canRecord}
          <div class="acts" role="group" aria-label="Voice message">
            {#if recording}
              <span role="status">Recording {clock(recSeconds)}</span>
              <Button onclick={stopRecording}>Stop</Button>
            {:else}
              <Button variant="secondary" onclick={() => void startRecording()}>Record a voice message</Button>
            {/if}
          </div>
          <p class="quiet">{voiceExplainer}</p>
          {#if recUrl && !recording}
            <audio controls src={recUrl} aria-label="Your recording, to listen to before you send it"></audio>
            <div class="acts"><Button variant="secondary" onclick={discardRecording}>Discard recording</Button></div>
          {/if}
        {/if}
        {#if picked.length > 0}
          <ul class="plain" aria-label="Files to send">
            {#each picked as f, i (f.name + i)}
              <li class="acts"><span>{f.name} ({sizeLabel(f.size)})</span><Button variant="secondary" onclick={() => (picked = picked.filter((_, j) => j !== i))}>Remove {f.name}</Button></li>
            {/each}
          </ul>
        {/if}
        {#if asking}
          <fieldset>
            <legend>Ask a poll</legend>
            <label class="f">Question <input bind:value={pollQuestion} maxlength="200" /></label>
            {#each pollOptions as _, i (i)}
              <label class="f">Option {i + 1} <input bind:value={pollOptions[i]} maxlength="100" /></label>
            {/each}
            {#if pollOptions.length < 20}<div class="acts"><Button variant="secondary" onclick={() => (pollOptions = [...pollOptions, ''])}>Add an option</Button></div>{/if}
            <label class="check"><input type="checkbox" bind:checked={pollMultiple} /> People can choose more than one</label>
            <label class="check"><input type="checkbox" bind:checked={pollAnonymous} /> Nobody sees who voted for what</label>
            <label class="check"><input type="checkbox" bind:checked={pollAllowAdd} /> People can add options</label>
            <label class="f">Results <select bind:value={pollResults}><option value="after_vote">After a person has voted</option><option value="always">Always</option><option value="after_close">After the poll closes</option></select></label>
            <p class="quiet">Only the people in this conversation now can see the poll and vote. Someone who joins later does not see it. A guardian who supervises a child here can read polls asked while supervision is on, but never who voted in an anonymous one.</p>
            <div class="acts"><Button busy={busy === 'ask'} disabled={pollQuestion.trim() === '' || pollOptions.filter((o) => o.trim() !== '').length < 2} onclick={() => void askPoll()}>Ask the poll</Button><Button variant="secondary" onclick={() => (asking = false)}>Cancel</Button></div>
          </fieldset>
        {:else}
          <div class="acts"><Button variant="secondary" onclick={() => (asking = true)}>Ask a poll</Button></div>
        {/if}
        <label class="f">Send later (optional) <input type="datetime-local" bind:value={later} /></label>
        {#if later}
          <p class="quiet">{scheduleExplainer}</p>
          <label class="f">Repeat <select bind:value={repeat}>{#each repeatChoices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}</select></label>
          {#if repeat !== ''}
            <label class="f">Repeat until (optional) <input type="datetime-local" bind:value={repeatUntil} /></label>
            <p class="quiet">{repeatExplainer}</p>
          {/if}
        {/if}
        <div class="acts">
          {#if later}<Button busy={busy === 'schedule'} disabled={text.trim() === '' && picked.length === 0} onclick={() => void schedule()}>Schedule</Button>{/if}
        </div>
        <div class="acts"><Button busy={busy === 'send'} disabled={text.trim() === '' && picked.length === 0} onclick={() => void send()}>Send</Button></div>
      {/if}
    </div>
  </Card>
{/if}

{#if current?.viaSupervision && supervisedPolls.length > 0}
  <Card title="Polls in this conversation">
    <p class="quiet">Polls asked while supervision was on. You can read them, not vote. Who voted in an anonymous poll is never shown.</p>
    <ul class="plain stack">
      {#each supervisedPolls as x (x.poll.id)}
        <li class="stack">
          <strong>{x.poll.question}</strong>{x.poll.closed ? ' (closed)' : ''}
          <ul class="plain">
            {#each x.poll.options as o (o.id)}<li>{o.text}{x.poll.resultsVisible ? `: ${o.votes ?? 0}` : ''}</li>{/each}
          </ul>
        </li>
      {/each}
    </ul>
  </Card>
{/if}

{#if scheduled.length > 0}
  <Card title="Scheduled messages">
    <ul class="plain stack">
      {#each scheduled as x (x.id)}
        <li class="stack">
          <span>{conversationName(conversations.find((c) => c.id === x.conversationId) ?? { kind: 'multi', title: 'a conversation', participants: [] }, group.membershipId)} · {sentAt(x.sendAt)} · {scheduledStateLine(x.state)}</span>
          {#if x.reason}<span class="quiet">{x.reason}</span>{/if}
          {#if editingSched === x.id}
            <label class="f">Message <textarea rows="2" maxlength="4000" bind:value={schedText}></textarea></label>
            <label class="f">Send at <input type="datetime-local" bind:value={schedWhen} /></label>
            {#if !x.files || x.files.length === 0}
              <label class="f">Repeat <select bind:value={schedRepeat}>{#each repeatChoices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}</select></label>
            {/if}
            <div class="acts"><Button busy={busy === `es${x.id}`} onclick={() => void saveSched(x.id)}>Save</Button><Button variant="secondary" onclick={() => (editingSched = '')}>Cancel editing</Button></div>
          {:else}
            <span>{x.text}</span>
            {#if x.repeat}<span class="quiet">{repeatLabel(x.repeat)}{x.repeatUntil ? `, until ${sentAt(x.repeatUntil)}` : ''}</span>{/if}
            {#if x.files && x.files.length > 0}<span class="quiet">With {x.files.map((f) => f.name).join(', ')}</span>{/if}
            <div class="acts">
              {#if x.state !== 'failed'}<Button variant="secondary" onclick={() => { editingSched = x.id; schedText = x.text; schedWhen = isoToLocal(x.sendAt); schedRepeat = x.repeat ?? ''; }}>Change</Button>{/if}
              {#if x.state === 'held'}<Button busy={busy === `sh${x.id}`} onclick={() => void act(`sh${x.id}`, () => api.sendHeldChat(group.groupId, x.id), 'Sent.')}>Send now</Button>{/if}
              <Button variant="secondary" busy={busy === `cs${x.id}`} onclick={() => void act(`cs${x.id}`, () => api.cancelScheduledChat(group.groupId, x.id), 'Cancelled. Nothing was sent.')}>Cancel this message</Button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </Card>
{/if}
  </div>
</div>

{#if canModerate}
  <Card title="Reported messages">
    <div class="stack">
      <p class="quiet">Only people a Group Admin has chosen to review reports see this. Opening a report shows the reported message and nothing else from its conversation, and each time it is opened is recorded for the next reviewer to see.</p>
      {#if reports.length === 0}<p class="quiet">Nothing has been reported.</p>{/if}
      <ul class="plain">
        {#each reports as r (r.id)}
          <li>
            <strong>{r.reporter}</strong>: {r.reason} <span class="quiet">{reportStateLine(r.state)}, {sentAt(r.createdAt)}</span>
            {#if r.state === 'open'}<Button variant="secondary" busy={busy === `o${r.id}`} onclick={() => void openReview(r.id)}>Review</Button>{/if}
          </li>
        {/each}
      </ul>
      {#if review}
        <div class="stack" role="group" aria-label="Reviewing a report">
          <p><strong>{review.sender}</strong> wrote, {sentAt(review.sentAt)}:</p>
          {#if review.held}<p>{review.deleted ? '(deleted) ' : ''}{review.text}</p>{:else}<p class="quiet">The content is no longer held.</p>{/if}
          {#if review.versions.length > 0}
            <ul class="plain sub" aria-label="Earlier versions">{#each review.versions as v (v.replacedAt)}<li>{v.text} <span class="quiet">replaced {sentAt(v.replacedAt)}</span></li>{/each}</ul>
          {/if}
          <p class="quiet">Opened by: {review.reads.map((x) => `${x.reviewer} ${sentAt(x.at)}`).join(', ')}</p>
          <div class="acts">
            <Button variant="secondary" busy={busy === `x${review.report.id}`} onclick={() => void resolve(review!.report.id, false)}>Dismiss report</Button>
            <Button busy={busy === `x${review.report.id}`} onclick={() => void resolve(review!.report.id, true)}>Remove for everyone</Button>
            <Button variant="secondary" onclick={() => (review = null)}>Close</Button>
          </div>
        </div>
      {/if}
    </div>
  </Card>
{/if}


{#if blocked.length > 0}
  <Card title="People you blocked">
    <div class="stack">
      <p class="quiet">You do not see what they send you and cannot message each other directly. They are not told. A guardian using Chat Supervision can still read a supervised conversation.</p>
      {#each blocked as p (p.membershipId)}
        <div class="acts"><span>{p.name}</span><Button variant="secondary" busy={busy === `u${p.membershipId}`} onclick={() => void act(`u${p.membershipId}`, () => api.setChatBlock(group.groupId, p.membershipId, false), `${p.name} is unblocked.`)}>Unblock</Button></div>
      {/each}
    </div>
  </Card>
{/if}

{#if group.isGroupAdmin}
  <Card title="Chat settings">
    <div class="stack">
      <p class="quiet">{settingsExplainer} Now: edit within {windowLabel(windows.editMinutes)}, delete for everyone within {windowLabel(windows.deleteMinutes)}.</p>
      <label class="f">Minutes to edit a message (1 to 1440) <input type="number" min="1" max="1440" bind:value={editMin} /></label>
      <label class="f">Minutes to delete for everyone (1 to 10080) <input type="number" min="1" max="10080" bind:value={deleteMin} /></label>
      <div class="acts"><Button busy={busy === 'windows'} onclick={() => void act('windows', () => api.setChatSettings(group.groupId, Number.parseInt(editMin, 10), Number.parseInt(deleteMin, 10)), 'Saved.')}>Save windows</Button></div>
      <h3>Files each person may send</h3>
      {#each fileKinds as k (k.membershipId)}
        <div class="acts">
          <span>{k.name}</span>
          <label class="check"><input type="checkbox" checked={k.images} onchange={(e) => void act(`fi${k.membershipId}`, () => api.setChatFileKinds(group.groupId, k.membershipId, e.currentTarget.checked, k.pdfs), 'Saved.')} /> Pictures</label>
          <label class="check"><input type="checkbox" checked={k.pdfs} onchange={(e) => void act(`fp${k.membershipId}`, () => api.setChatFileKinds(group.groupId, k.membershipId, k.images, e.currentTarget.checked), 'Saved.')} /> PDFs</label>
          <label class="check"><input type="checkbox" checked={k.voice !== false} onchange={(e) => void act(`fv${k.membershipId}`, () => api.setChatFileKinds(group.groupId, k.membershipId, k.images, k.pdfs, e.currentTarget.checked), 'Saved.')} /> Voice messages</label>
        </div>
      {/each}
    </div>
  </Card>

  <Card title="Who reviews reports">
    <div class="stack">
      <p class="quiet">Being a Group Admin does not let you read reported messages. Choose the people who review them; everyone in the group can see who they are. Until someone is chosen, a report is saved and nobody can open it.</p>
      {#each others.concat(members.filter((m) => m.membershipId === group.membershipId)) as m (m.membershipId)}
        <label class="check"><input type="checkbox" checked={moderators.some((p) => p.membershipId === m.membershipId)} onchange={(e) => void act(`m${m.membershipId}`, () => api.setChatModerator(group.groupId, m.membershipId, e.currentTarget.checked), 'Saved.')} /> {m.displayName}</label>
      {/each}
    </div>
  </Card>
{/if}

{#if sup && group.isGroupAdmin}
  <Card title="Chat Supervision">
    <div class="stack">
      <p class="quiet">For a child you are a guardian of. Turning it on lets you read only messages sent from then on, never earlier ones, and everyone in their conversations is told. Turning it off is announced too. In groups set up with the default, a Younger Child is supervised from the start by every Group Admin who may supervise; you can change that in the Chat permissions for the role or for one person.</p>
      {#each others as m (m.membershipId)}
        <div class="acts">
          <span>{m.displayName}{m.preset === 'younger_child' && !supervisedNow(m.membershipId) ? ' (Younger Child, not supervised)' : ''}</span>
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

<QuickAdd {api} groupId={group.groupId} open={makeOpen} initial={makeText} title="Make a task or event" onclose={() => (makeOpen = false)} onsaved={(t) => { makeOpen = false; note = t; }} />

<style>
  .two { display: grid; gap: var(--s3); align-items: start; }
  .side, .main { min-width: 0; }
  @media (min-width: 900px) {
    .two { grid-template-columns: minmax(16rem, 20rem) minmax(0, 1fr); }
  }
  .f { display: grid; gap: var(--s1); min-width: 0; }
  .f textarea, .f input, .f select { min-width: 0; font: inherit; min-height: var(--control-min); }
  fieldset { border: 1px solid var(--c-line); border-radius: var(--r-field); padding: var(--s2) var(--s3); display: grid; gap: var(--s2); min-width: 0; }
  .acts { display: flex; gap: var(--s2); flex-wrap: wrap; align-items: center; }
  .conv { min-height: var(--control-min); width: 100%; text-align: start; font: inherit; border: 0; border-radius: var(--r-field); background: var(--c-surface-2); color: var(--c-text); padding: var(--s2) var(--s3); cursor: pointer; }
  .conv[aria-current='true'] { background: var(--c-accent-soft); font-weight: bold; }
  /* Messages are rounded bubbles: mine in the soft accent, others on the soft fill. */
  .log { display: grid; gap: var(--s2); }
  .log li { padding: var(--s2) var(--s3); overflow-wrap: anywhere; background: var(--c-surface-2); border-radius: var(--r-card); max-width: 85%; justify-self: start; }
  .log li.mine { background: var(--c-accent-soft); justify-self: end; }
  .log li.system { background: none; justify-self: center; max-width: 100%; }
  .system { color: var(--c-muted); }
  .reacts { display: inline-flex; gap: var(--s1); flex-wrap: wrap; }
  .tight { gap: var(--s1); }
  .chip { min-height: var(--control-min); min-width: var(--control-min); font: inherit; border: 1px solid color-mix(in srgb, var(--c-secondary) 55%, transparent); border-radius: var(--r-button); background: transparent; color: var(--c-text); padding: 0 var(--s2); cursor: pointer; }
  .chip[aria-pressed='true'] { background: color-mix(in srgb, var(--c-secondary) 22%, transparent); border-color: var(--c-secondary); }
  .sub { padding-inline-start: var(--s3); }
</style>
