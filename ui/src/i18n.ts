import { computed, shallowRef } from 'vue'
import { de } from './locales/de.ts'
import { en, type Messages } from './locales/en.ts'

/** Every language of the interface. A new one is a file in locales/, a line here and a line in internal/app/language.go. */
export const catalogs = { en, de } satisfies Record<string, Messages>
export type Language = keyof typeof catalogs
const fallback: Language = 'en'
const remembered = 'ffd-language'

export const isLanguage = (code: string): code is Language => Object.hasOwn(catalogs, code)
const primary = (tag: string) => tag.toLowerCase().split('-')[0]

/** The first language the browser asks for that the interface speaks. */
export function detect(wanted: readonly string[]): Language {
  for (const tag of wanted) if (isLanguage(primary(tag))) return primary(tag) as Language
  return fallback
}

const browser = (): readonly string[] => (typeof navigator === 'undefined' ? [] : (navigator.languages ?? [navigator.language]))

const state = shallowRef<{ language: Language; locale: string }>({ language: fallback, locale: fallback })
export const language = computed(() => state.value.language)

/** Where the browser names a region for the language (en-GB, de-CH), dates and numbers are written its way. */
export const locale = () => state.value.locale

export function useLanguage(code: Language, wanted = browser()) {
  state.value = { language: code, locale: wanted.find((tag) => primary(tag) === code) ?? code }
  if (typeof document !== 'undefined') document.documentElement.lang = code
}

/** The texts of the current language. Reading one inside a template or a computed makes it follow a change. */
export const t = new Proxy({} as Messages, {
  get: (_, group) => catalogs[state.value.language][group as keyof Messages],
})

/** Before anybody is signed in: what this browser used last, else what it asks for. */
export function startLanguage() {
  const last = localStorage.getItem(remembered) ?? ''
  useLanguage(isLanguage(last) ? last : detect(browser()))
}

/** What the person chose wins, on every device. Without a choice the browser decides. */
export function followChoice(chosen: string) {
  if (isLanguage(chosen)) {
    localStorage.setItem(remembered, chosen) // so that the sign-in page speaks it too
    useLanguage(chosen)
  } else {
    localStorage.removeItem(remembered)
    useLanguage(detect(browser()))
  }
}

/** What "automatic" would be in this browser. */
export const detected = () => detect(browser())
