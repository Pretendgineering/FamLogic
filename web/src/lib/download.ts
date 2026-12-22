/** Hand a text file to the person's browser to save. */
export function saveText(filename: string, text: string, type = 'text/calendar'): void {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** A safe file name from a title: letters, digits, dashes. */
export function fileNameOf(title: string, ext: string): string {
  const base = title
    .normalize('NFKD')
    .replace(/[^\p{L}\p{N}]+/gu, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 60);
  return `${base || 'calendar'}.${ext}`;
}

/** The full address a calendar app needs, from the server's own path. */
export function feedUrl(path: string, origin: string): string {
  return new URL(path, origin).toString();
}
