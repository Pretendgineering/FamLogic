// Invitation links look like https://server/#/join/<token>. The token sits in
// the hash so it is never sent to the server in a page request or kept in logs.
const PREFIX = '#/join/';

export function parseJoinToken(hash: string): string | null {
  if (!hash.startsWith(PREFIX)) return null;
  const t = decodeURIComponent(hash.slice(PREFIX.length)).trim();
  return t === '' ? null : t;
}

export function joinLink(origin: string, token: string): string {
  return `${origin}/${PREFIX}${encodeURIComponent(token)}`;
}
