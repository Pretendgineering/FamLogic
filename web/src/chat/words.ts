import type { ChatConversation } from '../api/client';

/** The honest statement about how messages are kept. Shown on the Chat screen. */
export const sealedStatement =
  'Messages are sealed on the server, so the stored copy is unreadable without its key, but they are not end-to-end encrypted. A Server Admin who has been given elevated access can read private conversations.';

/** What a conversation is called in the list. A direct one is the other person's name. */
export function conversationName(c: Pick<ChatConversation, 'kind' | 'title' | 'participants'>, myId: string): string {
  if (c.kind === 'channel') return c.title || 'Everyone';
  if (c.title) return c.title;
  const others = c.participants.filter((p) => p.membershipId !== myId).map((p) => p.name);
  return others.length > 0 ? others.join(', ') : 'Just you';
}

/** Supervision is shown to everyone in a conversation, so nothing is covert. */
export function supervisedLine(c: Pick<ChatConversation, 'supervised' | 'supervisedBy' | 'viaSupervision'>): string {
  if (c.viaSupervision) return `You can read this only through Chat Supervision. You cannot write in it.`;
  if (!c.supervised) return '';
  return `Chat Supervision is on here. ${c.supervisedBy.join(' and ')} can read messages and polls sent while it is on.`;
}

/** The time a message was sent, for a line of text. */
export const sentAt = (iso: string): string => iso.slice(0, 16).replace('T', ' ') + ' UTC';

/** The spec's default windows (06L). The server enforces them; these only decide which buttons to offer. */
/** The default windows; a group can change them, and the Chat screen asks the server for the real ones. */
export const editWindowMs = 30 * 60 * 1000;
export const deleteWindowMs = 24 * 60 * 60 * 1000;

export const canEditNow = (m: { mine: boolean; kind: string; deleted?: boolean; sentAt: string }, now: number, windowMs: number = editWindowMs): boolean =>
  m.mine && m.kind === 'message' && !m.deleted && now - Date.parse(m.sentAt) <= windowMs;
export const canDeleteForEveryoneNow = (m: { mine: boolean; kind: string; deleted?: boolean; sentAt: string }, now: number, windowMs: number = deleteWindowMs): boolean =>
  m.mine && m.kind === 'message' && !m.deleted && now - Date.parse(m.sentAt) <= windowMs;

export const deletedPlaceholder = 'This message was deleted.';

/** Said before deleting for everyone: what others see, how long it is kept and who can read it meanwhile. */
export const deleteForEveryoneWarning =
  'Everyone in the conversation will see that a message was deleted. The deleted text is kept for 30 days in case it is reported, then removed for good. Nobody can read it in that time, because review of reported messages is still being built.';
export const deleteForMeWarning = 'This hides the message from your own view only. Everyone else still sees it.';

/** The reactions on offer, each with the words a screen reader says. */
export const reactionChoices: { emoji: string; label: string }[] = [
  { emoji: '\u{1F44D}', label: 'Thumbs up' },
  { emoji: '\u2764\uFE0F', label: 'Heart' },
  { emoji: '\u{1F602}', label: 'Laugh' },
  { emoji: '\u{1F389}', label: 'Celebrate' },
];

export const unreadLabel = (n: number): string => (n > 0 ? ` (${n} unread)` : '');

/**
 * Said when reporting: who sees the report and what happens to the message. Reviewers are named by a Group Admin,
 * so the words use the real names, and say plainly when nobody has been chosen.
 */
export function reportExplainer(reviewers: string[]): string {
  const who = reviewers.length > 0 ? `${reviewers.join(' and ')} ${reviewers.length === 1 ? 'is' : 'are'} chosen to review reports and will see` : 'Nobody in this group has been chosen to review reports yet. When someone is, they will see';
  return `${who} your reason and this one message, and nothing else from the conversation. The message is kept while the report is open, even if it is deleted. The person who wrote it is not told who reported it.`;
}

/** Said after reporting when nobody can review it: it is saved, and who else the person could talk to. */
export function noReviewerLine(talkTo: string[]): string {
  const who = talkTo.length > 0 ? `Talk to ${talkTo.join(' or ')}, who ${talkTo.length === 1 ? 'is a Group Admin' : 'are Group Admins'} here, or to an adult you trust in person.` : 'Talk to an adult you trust in person.';
  return `Your report is saved, but nobody here can review it yet. ${who}`;
}

export const reportStateLine = (state: string): string => (state === 'open' ? 'Waiting for review' : state === 'removed' ? 'Message removed for everyone' : 'Dismissed');

export const attachmentLimit = 5;
export const attachmentExplainer = 'Pictures and PDFs, up to 5 a message. Pictures are cleaned of their location, time and camera details before anyone else can see them.';
export function sizeLabel(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export const scheduleExplainer =
  'The message is kept sealed on the server and sent at that time. Just before it goes, the server checks again that you may send it there; if the people who would receive it have changed, it waits for you to look at it first.';
export const scheduledStateLine = (state: string): string =>
  state === 'held' ? 'Waiting for you to look at it' : state === 'failed' ? 'Could not be sent' : 'Waiting for its time';
/** A local date and time field value as an RFC 3339 time. Empty when it is not a time. */
export function whenToIso(local: string): string {
  const t = new Date(local);
  return Number.isNaN(t.getTime()) ? '' : t.toISOString();
}
/** An RFC 3339 time as the value of a local date and time field. */
export function isoToLocal(iso: string): string {
  const t = new Date(iso);
  if (Number.isNaN(t.getTime())) return '';
  const p = (n: number) => String(n).padStart(2, '0');
  return `${t.getFullYear()}-${p(t.getMonth() + 1)}-${p(t.getDate())}T${p(t.getHours())}:${p(t.getMinutes())}`;
}

export const addPeopleExplainer = 'They see only messages sent from now on, none from before, and a notice tells everyone who joined. Adding someone to a one-to-one chat starts a separate group conversation and leaves the original private.';

/** A number of minutes in words a person reads: 30 minutes, 2 hours, 1 day. */
export function windowLabel(minutes: number): string {
  if (minutes % 1440 === 0) return minutes === 1440 ? '1 day' : `${minutes / 1440} days`;
  if (minutes % 60 === 0) return minutes === 60 ? '1 hour' : `${minutes / 60} hours`;
  return minutes === 1 ? '1 minute' : `${minutes} minutes`;
}
export const settingsExplainer = 'How long after sending a person can edit a message or delete it for everyone. Anyone can always hide a message from their own view.';

export const repeatChoices: { value: string; label: string }[] = [
  { value: '', label: 'Send once' },
  { value: 'daily', label: 'Every day' },
  { value: 'weekly', label: 'Every week' },
  { value: 'monthly', label: 'Every month' }
];
export const repeatLabel = (repeat?: string): string => repeatChoices.find((c) => c.value === (repeat ?? ''))?.label ?? 'Send once';
export const repeatExplainer =
  'A repeating message goes out at the same time each day, week or month until the date you choose, and for a year at most. A message on the 31st goes on the last day of shorter months. If a time was missed, the missed ones are skipped. A repeating message cannot carry files. Cancelling it stops every one still to come.';

export const maxVoiceSeconds = 300;
export const voiceExplainer =
  'Press Record, speak, then Stop. You can listen to it before you send it. A voice message is sent on its own, up to 5 minutes. It is kept sealed on the server like any message, and FamLogic does not turn it into text.';
export const clock = (seconds: number): string => `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;
export const isVoice = (contentType: string): boolean => contentType.startsWith('audio/');
