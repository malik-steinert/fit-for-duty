import type { Imported } from './api.ts'
import { formatCount } from './format.ts'
import { t } from './i18n.ts'

const kinds = ['entries', 'workouts', 'measurements', 'goals'] as const

/** What a file holds for this diary, kind by kind. A kind the file does not have gets no line. */
export function importLines(file: Imported) {
  const lines = kinds
    .filter((kind) => file[kind].new + file[kind].known > 0)
    .map((kind) => ({ kind: t.transfer.kinds[kind], tally: t.transfer.tally(file[kind].new, formatCount(file[kind].new), file[kind].known, formatCount(file[kind].known)) }))
  if (file.settings.length) lines.push({ kind: t.transfer.settings, tally: file.settings.map((name) => t.transfer.names[name]).join(', ') })
  return lines
}

export const somethingNew = (file: Imported) => kinds.some((kind) => file[kind].new > 0) || file.settings.length > 0

/** One short sentence after reading in. The card before it said what came kind by kind. */
export function importSummary(file: Imported) {
  const records = kinds.reduce((sum, kind) => sum + file[kind].new, 0)
  return records + file.settings.length ? t.transfer.done(records, formatCount(records), file.settings.length) : t.transfer.nothingDone
}
