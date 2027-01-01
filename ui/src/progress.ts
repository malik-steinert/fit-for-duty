import type { ProgressDay, ProgressMeasure } from './api.ts'
import { formatPlain } from './format.ts'
import { describeSet, durationText } from './training.ts'

/** What a day reached in words: its best set, or the sum of the day where the measure adds up. */
export function reached(measure: ProgressMeasure, day: Pick<ProgressDay, 'value' | 'top'>) {
  if (day.value === null) return ''
  if (day.top) return describeSet(day.top)
  return measure === 'distance' ? `${formatPlain(day.value / 1000)} km` : durationText(Math.round(day.value))
}

/** How the chart counts a measure: per is how many stored units make one shown, least the span it shows at least. */
export const axis = (measure: ProgressMeasure) =>
  ({ weight: { per: 1, least: 5 }, assist: { per: 1, least: 5 }, reps: { per: 1, least: 5 }, distance: { per: 1000, least: 1 }, duration: { per: 60, least: 5 }, '': { per: 1, least: 0 } })[measure]
