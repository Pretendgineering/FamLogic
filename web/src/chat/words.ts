import type { ChatConversation } from '../api/client';

/** The honest statement about how messages are kept. Shown on the Chat screen. */
export const sealedStatement =
  'Messages are sealed on the server, so the stored copy is unreadable without its key, but they are not end-to-end encrypted. A Server Admin who has been given elevated access can read private conversations, and every such read is recorded in the audit log.';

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
  return `Chat Supervision is on here. ${c.supervisedBy.join(' and ')} can read messages sent while it is on.`;
}

/** The time a message was sent, for a line of text. */
export const sentAt = (iso: string): string => iso.slice(0, 16).replace('T', ' ') + ' UTC';
