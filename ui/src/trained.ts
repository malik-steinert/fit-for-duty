import type { TrainedWorkout } from './api.ts'
import { sureWord } from './energy.ts'
import { formatKcal } from './format.ts'
import { t } from './i18n.ts'
import { certainty } from './training.ts'

/** How long something took, in whole minutes, and in hours from one hour on. */
export function spanText(seconds: number) {
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes} min`
  return minutes % 60 ? `${Math.floor(minutes / 60)} h ${minutes % 60} min` : `${minutes / 60} h`
}

/** Round values below the top of a chart of minutes, two or three of them, for its horizontal lines. */
export function minuteLines(top: number): number[] {
  const step = [5, 15, 30, 60, 120, 240].find((size) => top / size < 4)
  if (!step) return []
  const lines = []
  for (let value = step; value < top; value += step) lines.push(value)
  return lines
}

/** A workout in one line: when, how long, how much, and what it burned as far as that is known. */
export function workoutLine(workout: TrainedWorkout) {
  const parts = [workout.ended ? `${workout.time}–${workout.ended}` : workout.time]
  if (workout.seconds !== null) parts.push(spanText(workout.seconds))
  parts.push(`${t.workout.exercises(workout.exercises)}, ${t.workout.sets(workout.sets)}`)
  if (workout.burned.kcal !== null) parts.push(`${sureWord(certainty(workout.burned))} ${formatKcal(workout.burned.kcal)} kcal`.trim())
  return parts.join(' · ')
}
