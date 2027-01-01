/**
 * An open page follows its diary: the server tells it when something changed on another device or through an access
 * key, and the page asks again for what it shows. The same stream says which script the server serves, so a page left
 * open over an update of the server learns of it at once (see fresh.ts).
 */

/** Names this page to the server, which then does not tell it about its own changes. New with every load. */
export const page = Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => (byte % 36).toString(36)).join('')

/** What a follower needs of an EventSource; the tests hand in one of their own. */
export interface Source {
  addEventListener(type: string, listener: (event: { data: string }) => void): void
  close(): void
  readonly readyState: number
}
const CLOSED = 2

/**
 * Follows a stream that open() begins. The browser connects again by itself when the stream breaks, and the server
 * says its build first every time: from the second time on that also means the page may have missed something.
 */
export function follower(open: () => Source, on: { build(served: string): void; changed(): void }) {
  let source: Source | null = null
  return {
    /** Begins to follow, unless it does already. A stream the server refused is begun anew. */
    start() {
      if (source && source.readyState !== CLOSED) return
      let connected = 0
      source = open()
      source.addEventListener('build', (event) => {
        on.build(event.data)
        if (++connected > 1) on.changed()
      })
      source.addEventListener('changed', () => on.changed())
    },
    stop() {
      source?.close()
      source = null
    },
  }
}
