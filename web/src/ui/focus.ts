// Closing a menu or dialog returns focus to what opened it.
export function rememberFocus(doc: { activeElement: Element | null }): () => void {
  const opener = doc.activeElement as (HTMLElement | null);
  return () => {
    if (opener && typeof opener.focus === 'function') opener.focus();
  };
}
