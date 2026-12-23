/** What each audit action reads as. An action not listed shows as it is stored. */
const labels: Record<string, string> = {
  'elevation.started': 'Turned on Server Admin Mode',
  'elevation.ended': 'Turned off Server Admin Mode',
  'elevation.expired': 'Server Admin Mode ran out',
  'elevation.refused': 'Server Admin Mode was refused',
  'private.opened': 'Opened a private record',
  'server.read': 'Looked at a server screen',
  'server.change': 'Changed a server setting',
  'member.admin.set': 'Changed who is a Group Admin',
  'member.removed': 'Removed a member',
  'member.preset.set': 'Changed a member\'s role',
  'member.overrides.reset': 'Reset a member\'s own permission changes',
  'preset.created': 'Made a new role',
  'preset.changed': 'Changed a role',
  'signin.totp.begun': 'Began setting up an authenticator app',
  'signin.totp.on': 'Turned on an authenticator app',
  'signin.totp.off': 'Turned off an authenticator app',
  'signin.pairing-code.created': 'Made a pairing code',
  'signin.pairing-code.revoked': 'Cancelled a pairing code',
  'signin.others-signed-out': 'Signed out every other device',
  'invitation.revoked': 'Cancelled an invitation',
  'key.app-password.created': 'Made an app password',
  'key.app-password.revoked': 'Cancelled an app password',
  'key.agent.created': 'Made a key for a tool',
  'key.agent.suspended': 'Paused a tool\'s key',
  'key.agent.resumed': 'Resumed a tool\'s key',
  'key.agent.revoked': 'Cancelled a tool\'s key',
  'key.webhook.created': 'Added a webhook',
  'key.webhook.deleted': 'Removed a webhook',
  'key.webhook.resumed': 'Resumed a webhook',
  'chat.supervision.on': 'Turned on Chat Supervision',
  'chat.supervision.off': 'Turned off Chat Supervision',
  'chat.supervised.read': 'Read a supervised conversation',
  'chat.report.made': 'Reported a chat message',
  'chat.reports.listed': 'Opened the list of chat reports',
  'chat.report.opened': 'Opened a chat report',
  'chat.report.resolved': 'Resolved a chat report',
  'emergency.card.opened': 'Opened someone\'s emergency card',
  'emergency.cards.listed': 'Looked at shared emergency cards',
  'export.made': 'Made an export',
  'camera.view.granted': 'Let someone view a camera',
  'camera.view.revoked': 'Took back a camera view',
  'camera.display.granted': 'Let a screen show a camera',
  'camera.display.revoked': 'Took a camera off a screen',
  'launcher.access.granted': 'Gave a device access',
  'launcher.access.revoked': 'Took back a device\'s access',
  'location.history.deleted': 'Deleted location history',
  'vault.editor.set': 'Changed who edits the vault',
  'vault.review.resolved': 'Settled a vault review',
  'retention.purged': 'Cleared out old records',
  'member.suspension.set': 'Suspended or reinstated a member',
  'member.left': 'A member left the group',
  'group.archived': 'Archived the group',
  'group.deletion.requested': 'Asked to delete the group',
  'group.deletion.approved': 'Approved deleting the group',
  'group.deletion.cancelled': 'Cancelled deleting the group',
  'task.restored': 'Restored a task',
  'task.version.restored': 'Put back an earlier version of a task',
  'event.restored': 'Restored a calendar event',
  'operator.restored': 'A backup was put back from the command line',
  'operator.backup.made': 'A backup was made from the command line',
  'operator.backup.copied': 'A backup was copied out from the command line',
  'operator.kit.exported': 'A recovery kit was written from the command line',
  'operator.kit.imported': 'Keys were put back from a recovery kit',
  'operator.outbound.released': 'Outgoing messages were released from the command line',
};
/** An ordinary delete is recorded as delete.<operationId>, for example delete.retireRecipe. It reads as Removed: recipe. */
const deleted = (action: string) => {
  if (!action.startsWith('delete.')) return '';
  const words = action
    .slice('delete.'.length)
    .replace(/^(delete|retire|remove|revoke|archive|cancel|withdraw|unpair|clear)/, '')
    .replace(/([A-Z])/g, ' $1')
    .trim()
    .toLowerCase();
  return `Removed: ${words || 'a record'}`;
};
export const auditLabel = (action: string) => labels[action] ?? (deleted(action) || action);
export const isDeletion = (action: string) => action.startsWith('delete.') || action.endsWith('.deleted') || action === 'member.removed';

/** The honest statement about what the log can and cannot do. Shown with the log. */
export const auditStatement =
  'Each entry carries a fingerprint of the one before it, so an entry that is changed or removed shows up when the chain is checked. That shows tampering. It cannot stop someone who controls this server\'s own files from rewriting the whole chain. Entries say what was done, never what was inside.';
