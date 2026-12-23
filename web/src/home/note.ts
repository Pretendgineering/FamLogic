/** A Note tile points at one Board note as "boardId/noticeId". */
export function splitNotice(v: string | undefined): { boardId: string; noticeId: string } | null {
  if (!v) return null;
  const i = v.indexOf('/');
  if (i < 1 || i === v.length - 1) return null;
  return { boardId: v.slice(0, i), noticeId: v.slice(i + 1) };
}
export const joinNotice = (boardId: string, noticeId: string): string => `${boardId}/${noticeId}`;
