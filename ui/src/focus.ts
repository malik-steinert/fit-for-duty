/** What rememberFocus needs of a page; a Document is one. */
type Page = { activeElement: unknown; body: unknown }
type Focusable = { isConnected: boolean; focus: (options?: { preventScroll: boolean }) => void }

/**
 * Remembers what has the keyboard now and returns the way back to it. A sheet calls this when it opens and goes the
 * way back when it is gone: a browser does that only for a dialog that is closed, and ours are taken off the page.
 * Without it, whoever closes a sheet with the keyboard starts again at the top of the page.
 */
export function rememberFocus(page: Page): () => void {
  const before = page.activeElement as Focusable | null
  return () => {
    if (before && before !== page.body && before.isConnected) before.focus({ preventScroll: true })
  }
}
