/**
 * What a page hands to the one that takes its place when it loads itself again after an update of the server: where
 * somebody was. The app never goes anywhere by itself, so the new page has to open at the same day, the same range
 * and the same place on the page. It is handed over once and only to a page that follows at once; opening the app
 * anew starts at today as before.
 */

const key = 'ffd-carry'
const fresh = 60_000 // a page that loads later than this is not the one that was meant

/** Writes down what is handed over. */
export function pack(values: Record<string, unknown>, now: number) {
  return JSON.stringify({ at: now, values })
}

/** Reads what was handed over; nothing if it is too old or not what pack wrote. */
export function unpack(raw: string | null, now: number): Record<string, unknown> {
  try {
    const { at, values } = JSON.parse(raw ?? '')
    const ok = typeof at === 'number' && now >= at && now - at < fresh && typeof values === 'object' && values !== null && !Array.isArray(values)
    return ok ? values : {}
  } catch {
    return {}
  }
}

const store = typeof sessionStorage === 'undefined' ? null : sessionStorage // the tests run without a browser
const got = unpack(store?.getItem(key) ?? null, Date.now())
store?.removeItem(key) // once: loading again by hand starts as the app always does
const held: Record<string, unknown> = {}

/** What the page before left under this name, if valid says it can be used. */
export function carried<T>(name: string, valid: (value: unknown) => value is T): T | undefined {
  const value = got[name]
  return valid(value) ? value : undefined
}

/** Notes what a page that takes this one's place should begin with. undefined takes it back. */
export function remember(name: string, value: unknown) {
  if (value === undefined) delete held[name]
  else held[name] = value
}

/** Hands over what was noted, just before the page loads itself again. */
export function handOver() {
  store?.setItem(key, pack({ ...held, scroll: Math.round(scrollY) }, Date.now()))
}
