import type { SetKind, Workout, WorkoutSet } from './api.ts'
import { formatPlain, parseNumber, toField } from './format.ts'
import { t } from './i18n.ts'

type Measure = Exclude<keyof WorkoutSet, 'exercise' | 'kind' | 'note'>
/** What a form holds for one set: text as typed. */
export type Row = Record<Measure, string> & { note: string }

/**
 * factor turns the unit of the form into the unit that is stored. decimals is how fine the stored number is kept:
 * kilograms to ten grams, metres whole (typed as kilometres with up to three decimals), km/h to a hundredth. The
 * server rounds the same way, see setDecimals in internal/app/workout.go; a test there compares the two. whole is for what is
 * counted: half a repetition is a mistake and is said so instead of being rounded.
 * Labels and messages are in the catalogs under the same keys.
 */
export const measures: Record<Measure, { low: number; high: number; decimals: number; factor?: number; whole?: boolean }> = {
  weight: { low: 0, high: 1000, decimals: 2 },
  assist: { low: 0, high: 500, decimals: 2 },
  reps: { low: 1, high: 10000, decimals: 0, whole: true },
  duration: { low: 1, high: 48 * 3600, decimals: 0 },
  distance: { low: 0, high: 1_000_000, decimals: 0, factor: 1000 },
  speed: { low: 0, high: 200, decimals: 2 },
  level: { low: 0, high: 1000, decimals: 1 },
  ascent: { low: 0, high: 20000, decimals: 0 },
  heart_rate: { low: 20, high: 250, decimals: 0 },
  kcal: { low: 0, high: 20000, decimals: 1 },
}
const all = Object.keys(measures) as Measure[]

/** The kind decides which fields the form offers. A value outside of them is still kept and shown. */
export const kinds: Record<SetKind, Measure[]> = {
  strength: ['weight', 'reps'],
  functional: ['reps', 'duration', 'weight'],
  cardio: ['duration', 'distance', 'speed', 'level', 'ascent', 'heart_rate', 'kcal'],
  other: ['duration', 'heart_rate', 'kcal'],
}

const pad = (n: number) => String(n).padStart(2, '0')

/** "20" are minutes, "20:30" minutes and seconds, "1:05:00" hours. Null for an empty field, NaN for nonsense. */
export function parseDuration(text: string): number | null {
  const compact = text.replace(/\s/g, '')
  if (compact === '') return null
  if (!compact.includes(':')) {
    const minutes = /^\d+([.,]\d+)?$/.test(compact) ? parseNumber(compact) : NaN
    return Math.round(minutes! * 60)
  }
  const parts = compact.split(':')
  if (parts.length > 3 || !parts.every((part) => /^\d+$/.test(part)) || parts.slice(1).some((part) => Number(part) > 59)) return NaN
  return parts.reduce((sum, part) => sum * 60 + Number(part), 0)
}

export function durationField(seconds: number | null) {
  if (seconds === null) return ''
  const [h, m, s] = [Math.floor(seconds / 3600), Math.floor((seconds % 3600) / 60), seconds % 60]
  if (h) return `${h}:${pad(m)}:${pad(s)}`
  return s ? `${m}:${pad(s)}` : String(m)
}

export function durationText(seconds: number) {
  const [h, m, s] = [Math.floor(seconds / 3600), Math.floor((seconds % 3600) / 60), seconds % 60]
  if (h) return `${h}:${pad(m)}${s ? `:${pad(s)}` : ''} h`
  if (!m) return `${s} s`
  return s ? `${m}:${pad(s)} min` : `${m} min`
}

export const toRow = (set: WorkoutSet): Row => ({
  ...(Object.fromEntries(all.map((key) => {
    const value = set[key]
    if (value === null) return [key, '']
    return [key, key === 'duration' ? durationField(value) : toField(value / (measures[key].factor ?? 1))]
  })) as Record<Measure, string>),
  note: set.note,
})

export const emptyRow = (): Row => ({ ...(Object.fromEntries(all.map((key) => [key, ''])) as Record<Measure, string>), note: '' })

/** Returns the set, or the sentence that tells what to correct. */
export function toSet(exercise: string, kind: SetKind, row: Row): WorkoutSet | string {
  const name = exercise.trim().replace(/\s+/g, ' ')
  if (!name) return t.workout.exerciseMissing
  const set: WorkoutSet = { exercise: name, kind, weight: null, assist: null, reps: null, duration: null, distance: null, speed: null, level: null,
    ascent: null, heart_rate: null, kcal: null, note: row.note.trim() }
  for (const key of all) {
    const { factor = 1, low, high, decimals, whole } = measures[key]
    const typed = key === 'duration' ? parseDuration(row[key]) : parseNumber(row[key])
    if (typed === null) continue
    // As fine as the server keeps it, so that the form shows again exactly what it saved.
    const value = whole ? typed : Math.round(typed * factor * 10 ** decimals) / 10 ** decimals
    if (!(value >= low && value <= high) || (whole && !Number.isInteger(value))) return t.measureWrong[key]
    set[key] = value
  }
  return set
}

export interface Block {
  exercise: string
  kind: SetKind
  sets: WorkoutSet[]
  /** Where each set stood in the workout, see inOrder. */
  places: number[]
}

/**
 * All sets of one exercise belong together, in the order the exercises first appear. In a superset they alternate with
 * another exercise; the form shows each exercise once all the same, and places remembers the order they were done in.
 */
export function groupSets(sets: WorkoutSet[]): Block[] {
  const blocks: Block[] = []
  sets.forEach((set, place) => {
    const known = blocks.find((block) => block.kind === set.kind && block.exercise.toLowerCase() === set.exercise.toLowerCase())
    if (known) (known.sets.push(set), known.places.push(place))
    else blocks.push({ exercise: set.exercise, kind: set.kind, sets: [set], places: [place] })
  })
  return blocks
}

/**
 * The reverse of groupSets for what a form holds: one list of rows per exercise. A row keeps its place, one that was
 * added follows the row above it, and a new exercise comes after everything that has a place.
 */
export function inOrder<T>(blocks: { place: number | null; value: T }[][]): T[] {
  const keyed: { at: number; value: T }[] = []
  for (const rows of blocks) {
    let above = Infinity // nothing above yet: behind everything that has a place
    for (const row of rows) {
      if (row.place !== null) above = row.place
      keyed.push({ at: above, value: row.value })
    }
  }
  // Sorting keeps rows with the same key in the order they were pushed, which is the order of the form.
  return keyed.sort((a, b) => (a.at === b.at ? 0 : a.at < b.at ? -1 : 1)).map((row) => row.value)
}

/** A note that every set of an exercise repeats says something about the exercise: it stays on the first set only. */
export function sharedNotes(sets: WorkoutSet[]): WorkoutSet[] {
  const repeated = sets.length > 1 && sets[0].note !== '' && sets.every((set) => set.note === sets[0].note)
  return repeated ? sets.map((set, i) => (i ? { ...set, note: '' } : set)) : sets
}

const minutes = (clock: string) => Number(clock.slice(0, 2)) * 60 + Number(clock.slice(3))

/**
 * The workout that the next exercise most likely belongs to: the latest one of today that began within the last three
 * hours. Later the same day it is rather a workout of its own, and for another day nobody is in the gym right now.
 */
export function running(workouts: Workout[], day: string, today: string, clock: string): Workout | null {
  if (day !== today) return null
  const begun = workouts.filter((w) => w.day === day && minutes(w.time) <= minutes(clock) && minutes(clock) - minutes(w.time) <= 180)
  return begun.sort((a, b) => minutes(a.time) - minutes(b.time)).at(-1) ?? null
}

/** A workout that is called like one of its exercises gets a plain title once more is added; any other title stays (empty). */
export function titleAfterAdding(workout: Workout) {
  const title = workout.name.trim().toLowerCase()
  return workout.sets.some((set) => set.exercise.toLowerCase() === title) ? t.common.workout : ''
}

/**
 * What repeating a workout starts from: its title and its sets with everything that was planned. Energy and heart rate
 * were measured on that day and would pass as measured today; the remark next to them described that run.
 */
export const asTemplate = (workout: Workout) => ({
  name: workout.name,
  sets: workout.sets.map((set) => ({ ...set, heart_rate: null, kcal: null, note: set.kcal === null && set.heart_rate === null ? set.note : '' })),
})

export type Certainty = 'exact' | 'about' | 'atLeast'
/**
 * How sure the energy of a workout or of a day is. A part that could not even be estimated makes it a lower bound,
 * an estimated part makes it "about", and only what was measured throughout is exact.
 */
export function certainty(burned: { estimated: number; complete?: boolean; missing?: number }): Certainty {
  if (burned.complete === false || (burned.missing ?? 0) > 0) return 'atLeast'
  return burned.estimated > 0 ? 'about' : 'exact'
}

/** The end of a workout as typed: null if left empty, undefined if it is not after the beginning. */
export const endOf = (began: string, ended: string) => (ended === '' ? null : ended > began ? ended : undefined)

export function describeSet(set: WorkoutSet) {
  const n = (value: number, factor = 1) => formatPlain(value / factor)
  const parts: string[] = []
  const help = set.assist === null ? null : t.workout.assisted(n(set.assist))
  if (set.weight !== null && set.reps !== null) parts.push(`${n(set.weight)} kg × ${n(set.reps)}`)
  else if (set.weight !== null) parts.push(`${n(set.weight)} kg`)
  else if (help && set.reps !== null) parts.push(`${help} × ${n(set.reps)}`)
  else if (set.reps !== null) parts.push(t.workout.reps(n(set.reps)))
  if (help && (set.weight !== null || set.reps === null)) parts.push(help)
  if (set.duration !== null) parts.push(durationText(set.duration))
  if (set.distance !== null) parts.push(`${n(set.distance, 1000)} km`)
  if (set.speed !== null) parts.push(`${n(set.speed)} km/h`)
  if (set.level !== null) parts.push(t.workout.level(n(set.level)))
  if (set.ascent !== null) parts.push(t.workout.ascent(n(set.ascent)))
  if (set.heart_rate !== null) parts.push(t.workout.heartRate(n(set.heart_rate)))
  return parts.join(' · ')
}

/**
 * What a workout of several exercises consisted of, one line per exercise: equal sets are counted ("3 × 60 kg × 10"),
 * different ones are listed, at most four of them.
 */
export function exerciseLines(workout: Workout): { exercise: string; sets: string }[] {
  const blocks = groupSets(workout.sets)
  if (blocks.length < 2) return []
  return blocks.map((block) => {
    const told = block.sets.map(describeSet)
    const same = told.every((text) => text === told[0])
    const listed = told.filter(Boolean)
    const sets = same ? (told.length > 1 && told[0] ? `${told.length} × ${told[0]}` : told[0]) : [...listed.slice(0, 4), ...(listed.length > 4 ? [`+${listed.length - 4}`] : [])].join(', ')
    return { exercise: block.exercise, sets }
  })
}

/** What the set in this row was last time, for comparison while logging; empty if there was none. */
export const before = (last: WorkoutSet[], row: number) => (last[row] ? describeSet(last[row]) : '')

/** One line for the list of a day. */
export function summary(workout: Workout) {
  const { sets } = workout
  if (sets.length === 1) return describeSet(sets[0]) || sets[0].exercise
  const exercises = new Set(sets.map((set) => set.exercise.toLowerCase())).size
  return exercises === 1 ? `${sets[0].exercise}, ${t.workout.sets(sets.length)}` : `${t.workout.exercises(exercises)}, ${t.workout.sets(sets.length)}`
}
