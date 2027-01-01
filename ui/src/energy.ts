import { t } from './i18n.ts'

/** How far a number can be trusted: measured, estimated, or a bound. */
export type Sure = 'exact' | 'about' | 'atLeast' | 'atMost'
export const sureWord = (how: Sure) => ({ exact: '', about: t.day.estimatedShort, atLeast: t.day.atLeastShort, atMost: t.day.atMostShort })[how]

/** What a day cost is an estimate, and a lower bound while a workout has a part nobody could estimate. */
export const needSure = (need: { complete: boolean }): Sure => (need.complete ? 'about' : 'atLeast')

/**
 * A balance reads as a deficit or a surplus of a positive amount. Where more was burned than is known,
 * the deficit is at least that large and the surplus at most.
 */
export function readBalance(balance: number, need: { complete: boolean }) {
  const kcal = Math.round(balance)
  const kind = kcal < 0 ? ('deficit' as const) : kcal > 0 ? ('surplus' as const) : ('even' as const)
  const how: Sure = need.complete ? 'about' : kind === 'deficit' ? 'atLeast' : 'atMost'
  return { kind, kcal: Math.abs(kcal), how }
}
