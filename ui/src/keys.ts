import type { AccessKey } from './api.ts'
import { dayFigures } from './format.ts'
import { t } from './i18n.ts'

/** What the list says below the name of a key: since when there is one, and when it was last used. */
export const keyLine = (key: AccessKey) => [t.keys.created(dayFigures(key.created.slice(0, 10))), key.used ? t.keys.used(dayFigures(key.used)) : t.keys.unused].join(' · ')

/** A request with the key that reads one day, for a terminal. */
export const exampleOf = (origin: string, token: string, day: string) => `curl -H "Authorization: Bearer ${token}" ${origin}/api/days/${day}`
