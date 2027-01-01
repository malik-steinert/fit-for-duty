/**
 * Keeps an open page from outliving its server. An app left open on a phone goes on running the script it was
 * loaded with, and after an update of the server that script may ask in ways the server no longer answers. Every
 * answer names the script the served page runs (X-FFD-Build); a page that runs another one loads itself again
 * when nobody is in the middle of something, and the new page opens where this one was (carry.ts).
 */
import { handOver } from './carry.ts'

/** The name the build gave a script, from its address; empty where the page is not a build. */
export function scriptOf(address: string) {
  return /\/assets\/(index-[^/]+\.js)$/.exec(address)?.[1] ?? ''
}

/**
 * Whether a page that runs the script mine should load again when the server serves another. triedFor is the script
 * it last loaded again for: once is enough, a cache in between that keeps the old page must not make it spin.
 */
export function behind(mine: string, served: string | null, triedFor: string | null) {
  return mine !== '' && !!served && served !== mine && served !== triedFor
}

const mine = scriptOf(import.meta.url)
const tried = 'ffd-loaded-again-for'
let wanted = ''

const quiet = 5000 // nobody is in the middle of something after this long without a touch or a key
let touched = 0
let listening = false

/**
 * Whether the page may be replaced now, given when it was last touched. Nothing may be lost or interrupted: no
 * sheet or menu is open, nothing is being typed, no notice is showing, and nobody has just touched the page.
 */
export function idle(now: number, lastTouched: number, page: { sheet: boolean; menu: boolean; typing: boolean; notice: boolean }) {
  return !page.sheet && !page.menu && !page.typing && !page.notice && now - lastTouched >= quiet
}

function idleNow() {
  const active = document.activeElement
  return idle(Date.now(), touched, {
    sheet: !!document.querySelector('dialog[open]'),
    menu: !!document.querySelector('[aria-expanded="true"]'),
    typing: active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement || active instanceof HTMLSelectElement || (active instanceof HTMLElement && active.isContentEditable),
    notice: !!document.querySelector('[role="status"] p'), // gone after a few seconds, and it may offer to undo something
  })
}

let waiting = 0

function loadAgain() {
  if (!idleNow()) return
  clearInterval(waiting)
  sessionStorage.setItem(tried, wanted)
  handOver() // the new page opens where this one was, see carry.ts
  location.reload()
}

/** Called with what the server says about its build: on every answer, and in the stream an open page follows. */
export function noticeBuild(served: string | null) {
  if (wanted || !behind(mine, served, sessionStorage.getItem(tried))) return
  wanted = served!
  if (!listening) {
    listening = true
    touched = Date.now() // whoever has the page open may be about to do something
    for (const kind of ['pointerdown', 'keydown', 'wheel', 'touchstart', 'scroll']) addEventListener(kind, () => (touched = Date.now()), { capture: true, passive: true })
  }
  // Not while somebody is at it: look again until the page has been left alone for a moment.
  waiting = window.setInterval(loadAgain, 1000)
}
