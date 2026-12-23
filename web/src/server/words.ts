/** What each audit action reads as. An action not listed shows as it is stored. */
const labels: Record<string, string> = {
  'elevation.started': 'Turned on Server Admin Mode',
  'elevation.ended': 'Turned off Server Admin Mode',
  'elevation.expired': 'Server Admin Mode ran out',
  'elevation.refused': 'Server Admin Mode was refused',
  'private.opened': 'Opened a private record',
  'server.read': 'Looked at a server screen',
  'server.change': 'Changed a server setting',
};
export const auditLabel = (action: string) => labels[action] ?? action;

/** The honest statement about what the log can and cannot do. Shown with the log. */
export const auditStatement =
  'Each entry carries a fingerprint of the one before it, so an entry that is changed or removed shows up when the chain is checked. That shows tampering. It cannot stop someone who controls this server\'s own files from rewriting the whole chain. Entries say what was done, never what was inside.';
