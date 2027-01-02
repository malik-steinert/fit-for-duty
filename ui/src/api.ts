import { noticeBuild } from './fresh.ts'
import { page } from './live.ts'
import { t } from './i18n.ts'
import type { CarbUnit } from './insulin.ts'

export interface Entry {
  id: number
  day: string
  time: string
  name: string
  amount: number | null
  unit: 'g' | 'ml'
  kcal: number
  protein: number | null
  carbs: number | null
  /** Grams, part of the carbohydrates. */
  sugar: number | null
  fat: number | null
  /** Milligrams. */
  caffeine: number | null
  source: 'manual' | 'ai'
}
export type EntryInput = Omit<Entry, 'id'> & { estimate?: Estimate }
export interface Total {
  entries: number
  kcal: number
  protein: number | null
  carbs: number | null
  sugar: number | null
  fat: number | null
  caffeine: number | null
  missing_protein: number
  missing_carbs: number
  missing_sugar: number
  missing_fat: number
  missing_caffeine: number
}
export interface Goal {
  valid_from: string
  kcal: number
  protein: number | null
  carbs: number | null
  fat: number | null
}
export type SetKind = 'strength' | 'functional' | 'cardio' | 'other'
/** One set, or one go on a machine, one walk, one game session. Null is unknown. */
export interface WorkoutSet {
  exercise: string
  kind: SetKind
  /** Kilograms. */
  weight: number | null
  /** Kilograms an assisted machine takes off the body weight. */
  assist: number | null
  reps: number | null
  /** Seconds. */
  duration: number | null
  /** Metres. */
  distance: number | null
  /** Kilometres per hour. */
  speed: number | null
  level: number | null
  /** Metres climbed. */
  ascent: number | null
  heart_rate: number | null
  kcal: number | null
  note: string
}
export interface Workout {
  id: number
  day: string
  time: string
  /** When it was over, HH:MM. Without it the time between sets cannot be estimated. */
  ended: string | null
  name: string
  note: string
  /** Energy of the whole session as a watch measured it; replaces the sum of the sets. */
  kcal: number | null
  source: 'manual' | 'ai'
  sets: WorkoutSet[]
  /** What it burned: measured plus estimated. Only on what the server sends with a day. */
  burned?: { kcal: number | null; estimated: number; complete: boolean }
}
/** What the model read. Kept with the confirmed workout, never shown as fact. */
export interface WorkoutEstimate {
  name: string
  kcal: number | null
  sets: WorkoutSet[]
  note: string
  model: string
}
export type WorkoutInput = Omit<Workout, 'id' | 'burned'> & { estimate?: WorkoutEstimate }
/** Something done before, with the sets of the last time. */
export interface Exercise {
  exercise: string
  kind: SetKind
  day: string
  sets: WorkoutSet[]
}
/** A key for another program. token is there once, in the answer that makes the key. */
export interface AccessKey {
  id: number
  name: string
  /** May change the diary, not only read it. */
  write: boolean
  created: string
  /** The last day it was used, empty before the first time. */
  used: string
  token?: string
}
/** How many records of a kind a file holds that are new here, and how many the diary holds already. */
export interface Tally {
  new: number
  known: number
}
/** What an export holds for this diary. saved says whether it was read in or only looked at. */
export interface Imported {
  /** The account the file was exported from. */
  from: string
  exported: string
  entries: Tally
  workouts: Tally
  measurements: Tally
  goals: Tally
  /** What is not set here and comes from the file. */
  settings: ('language' | 'carb_unit' | 'height' | 'born' | 'sex' | 'activity' | 'picture')[]
  saved: boolean
}
/** What the label of a packaged food says per 100 g or ml. Null is what the product database does not know. */
export interface Product {
  name: string
  unit: 'g' | 'ml'
  kcal: number | null
  protein: number | null
  carbs: number | null
  sugar: number | null
  fat: number | null
  caffeine: number | null
  /** The size of one serving and of the whole package, in the unit. */
  serving: number | null
  package: number | null
}
/** A workout in short, as the history lists it. */
export interface TrainedWorkout {
  id: number
  name: string
  time: string
  ended: string | null
  /** Null if nobody said when it ended. */
  seconds: number | null
  /** Different exercises. */
  exercises: number
  sets: number
  burned: { kcal: number | null; estimated: number; complete: boolean; needs: string }
}
/** The workouts of a period. seconds leave out the untimed ones; previous counts the period of the same length before. */
export interface Trained {
  days: { day: string; seconds: number | null; untimed: number; workouts: TrainedWorkout[] }[]
  workouts: number
  trained_days: number
  seconds: number
  untimed: number
  previous: number
}
export type ProgressMeasure = '' | 'weight' | 'assist' | 'reps' | 'distance' | 'duration'
/** What was done of an exercise on one day: value is the best set in the measure, or the sum of the day for distance and duration. */
export interface ProgressDay {
  day: string
  value: number | null
  /** The best set; null where the value is a sum. */
  top: WorkoutSet | null
  sets: WorkoutSet[]
}
/** One exercise over a period, with its best and its latest day ever. */
export interface Progress {
  exercise: string
  measure: ProgressMeasure
  days: ProgressDay[]
  best: ProgressDay | null
  latest: ProgressDay | null
}
/** With a missing workout the sum is a lower bound. */
export interface Burned {
  workouts: number
  kcal: number | null
  /** The part of kcal that is estimated from time and body weight. */
  estimated: number
  /** Workouts with a part that could not even be estimated. */
  missing: number
  /** What an estimate of that part waits for. */
  needs: '' | 'weight' | 'end'
}
/** What can be measured; the server says the same names in body_kinds of the session, with what is plausible. */
export type BodyKind = 'weight' | 'waist' | 'blood_pressure' | 'resting_pulse' | 'temperature' | 'body_fat'
export interface Limits {
  low: number
  high: number
}
export interface BodyLimits extends Limits {
  kind: BodyKind
  /** Set for the one kind that has two values. */
  lower: Limits | null
  /** How fine the kind is kept: what a scale, a tape or a thermometer shows. The server rounds to it. */
  decimals: number
}
/** One value of the body at one moment. A blood pressure has two: value is the upper one, lower the lower one. */
export interface Measurement {
  id: number
  day: string
  time: string
  kind: BodyKind
  value: number
  lower?: number
}
export type MeasurementInput = Omit<Measurement, 'id'>
/** One kind of measurement over the days up to today, with the last value of each measured day. */
export interface Series {
  kind: BodyKind
  days: { day: string; value: number | null; lower?: number }[]
  /** The last measurement up to today, however long ago. */
  latest: Measurement | null
  /** Last minus first measured day of the period, null unless two days were measured. */
  change: number | null
  /** How many days of the period have a value, and the mean of those values. */
  measured: number
  mean: number | null
  mean_lower?: number
}
/** What a day costs: everyday life (resting times the level of everyday activity) plus workouts. */
export interface Need {
  everyday: number | null
  kcal: number | null
  /** False while a workout has a part nobody could estimate; kcal is a lower bound then. */
  complete: boolean
  /** What the estimate waits for; empty once there is one. */
  missing: ('weight' | 'born' | 'sex')[]
}
export type Activity = 'sitting' | 'mixed' | 'standing' | 'heavy'
/** What is set once about the body. */
export interface Basics {
  height: number | null
  born: number | null
  sex: '' | 'f' | 'm'
  activity: '' | Activity
}
export interface Day {
  day: string
  goal: Goal | null
  total: Total
  entries: Entry[]
  workouts: Workout[]
  burned: Burned
  need: Need
  /** Eaten minus need: negative is a deficit. Null without logged food or without a known need. */
  balance: number | null
  measurements: Measurement[]
}
export interface History {
  days: { day: string; total: Total | null; goal: number | null; burned: Burned | null; need: Need; balance: number | null }[]
  logged_days: number
  average: number | null
  previous_average: number | null
}

export interface Item {
  name: string
  grams: number
  kcal: number
  protein: number | null
  carbs: number | null
  sugar: number | null
  fat: number | null
  caffeine: number | null
}
/** What the model proposed. Kept with the confirmed entry, never shown as fact. */
export interface Estimate {
  name: string
  items: Item[]
  note: string
  model: string
}
/** Who is signed in. Without the server's own login there is nothing to sign out of and no account to manage. */
export interface Session {
  user: string
  /** What the person chose for the interface; empty lets the browser decide. */
  language: string
  /** Centimetres, null until it is set in the account. */
  height: number | null
  /** Year of birth, sex and the level of everyday activity, for the estimate of what a day costs. */
  born: number | null
  sex: '' | 'f' | 'm'
  activity: '' | Activity
  /** How the person counts carbohydrates for insulin; empty for everybody who does not, and nothing of it is shown. */
  carb_unit: '' | CarbUnit
  /** The version of the profile picture, empty without one. It changes with the picture. */
  avatar: string
  login: boolean
  admin: boolean
  /** The server looks packaged food up by its barcode. */
  products: boolean
  /** What can be measured, in the order it is offered, with what is plausible for a person. */
  body_kinds: BodyLimits[]
  /** Where the source of the program is. */
  source: string
  /** The release the server runs, such as 0.28.1. */
  version: string
}
/** Where the profile picture of the signed-in person is. The version makes a new picture a new address. */
export const avatarAddress = (session: Session) => (session.avatar ? `/api/avatar?v=${session.avatar}` : '')

/** What the model was asked for: a sum over days, people or models. */
export interface Usage {
  requests: number
  /** Of the requests: without an answer. */
  failed: number
  tokens_in: number
  tokens_out: number
  /** US dollars, of the requests counted in costed. */
  cost: number
  /** Of the requests: with a known cost. */
  costed: number
}
/** name is a model or a person; empty stands for accounts that were deleted. */
export type UsageOf = Usage & { name: string }
export interface UsageReport {
  from: string
  /** Whether anything was ever counted, in this period or before. */
  recorded: boolean
  total: Usage
  models: UsageOf[]
  people: UsageOf[]
}
/** The AI service in force, as an admin sees it. The key itself is never sent. */
export interface ModelSettings {
  /** Where it comes from; empty without a service. */
  source: '' | 'admin' | 'environment'
  url: string
  model: string
  key: boolean
  /** A key is stored, but sealed with another app key. */
  key_unreadable: boolean
  /** JSON text, or empty. */
  extra: string
  /** US dollars per million tokens. */
  price_in: number | null
  price_out: number | null
  /** The server has an app key, so it can keep an API key. */
  keeps_keys: boolean
  /** The environment names a service, which applies once what is saved here is removed. */
  fallback: boolean
}
/** key: null keeps the one in force, empty removes it. */
export interface ModelProposal {
  url: string
  model: string
  key: string | null
  extra: string
  price_in: number | null
  price_out: number | null
}
/** What the list of models of a service says about one model; listed is null where nobody can read the list. */
export interface ModelListed {
  listed: boolean | null
  price_in: number | null
  price_out: number | null
}

export interface User {
  name: string
  admin: boolean
  /** Has no password and cannot sign in. */
  locked: boolean
  created: string
}

async function call<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const form = body instanceof FormData || body instanceof Blob // sent as they are
  let response: Response
  try {
    response = await fetch(path, {
      method,
      signal,
      redirect: 'manual',
      // The page says which it is, so that the server tells the others about a change and not this one.
      headers: { 'X-FFD-Page': page, ...(body === undefined || form ? {} : { 'Content-Type': 'application/json' }) },
      body: body === undefined ? undefined : form ? body : JSON.stringify(body),
    })
  } catch (error) {
    if (signal?.aborted) throw error
    throw new Error(t.errors.unreachable)
  }
  noticeBuild(response.headers.get('X-FFD-Build'))
  if (response.type === 'opaqueredirect') {
    location.reload() // the login proxy wants a new sign-in
    throw new Error(t.errors.expired)
  }
  if (!response.ok) {
    const problem = await response.json().catch(() => ({}))
    const known = (t.problems as Record<string, string>)[problem.code] // the codes the server sends, see problems in the catalogs
    if (known) throw new Error(known + (problem.detail ? ` (${problem.detail})` : ''))
    // App.vue asks for the password, or for the first account where nobody has one yet.
    if (response.status === 401 && problem.login) dispatchEvent(new CustomEvent('signed-out', { detail: { first: problem.setup === true } }))
    const messages: Record<number, string> = { 400: t.errors.rejected, 401: t.errors.signedOut, 404: t.errors.gone }
    throw new Error(messages[response.status] ?? t.errors.server)
  }
  return response.status === 204 ? (undefined as T) : response.json()
}

export const api = {
  session: () => call<Session>('GET', '/api/session'),
  /** Empty takes the choice back. */
  setLanguage: (language: string) => call<void>('PUT', '/api/language', { language }),
  /** null takes it back. */
  setBasics: (basics: Basics) => call<void>('PUT', '/api/basics', basics),
  setCarbUnit: (unit: '' | CarbUnit) => call<void>('PUT', '/api/carb-unit', { carb_unit: unit }),
  setAvatar: (picture: Blob) => call<void>('PUT', '/api/avatar', picture),
  removeAvatar: () => call<void>('DELETE', '/api/avatar'),
  measurements: (kind: BodyKind, today: string, days: number) => call<Series>('GET', `/api/measurements?kind=${kind}&today=${today}&days=${days}`),
  addMeasurement: (measurement: MeasurementInput) => call<Measurement>('POST', '/api/measurements', measurement),
  updateMeasurement: (id: number, measurement: MeasurementInput) => call<Measurement>('PUT', `/api/measurements/${id}`, measurement),
  removeMeasurement: (id: number) => call<void>('DELETE', `/api/measurements/${id}`),
  keys: () => call<AccessKey[]>('GET', '/api/keys'),
  /** current is the password, where the app has one of its own. */
  addKey: (name: string, write: boolean, current: string) => call<AccessKey>('POST', '/api/keys', { name, write, current }),
  removeKey: (id: number) => call<void>('DELETE', `/api/keys/${id}`),
  users: () => call<User[]>('GET', '/api/users'),
  addUser: (name: string, password: string, admin: boolean) => call<User>('POST', '/api/users', { name, password, admin }),
  updateUser: (name: string, change: { password?: string; admin?: boolean }) => call<void>('PUT', `/api/users/${encodeURIComponent(name)}`, change),
  removeUser: (name: string) => call<void>('DELETE', `/api/users/${encodeURIComponent(name)}`),
  changePassword: (current: string, next: string) => call<void>('PUT', '/api/password', { current, new: next }),
  renameAccount: (current: string, name: string) => call<void>('PUT', '/api/account', { current, name }),
  deleteAccount: (current: string) => call<void>('DELETE', '/api/account', { current }),
  signOutOthers: () => call<void>('DELETE', '/api/sessions/others'),
  login: (user: string, password: string) => call<void>('POST', '/api/login', { user, password }),
  /** Creates the first account of a new installation and signs it in. */
  setup: (user: string, password: string) => call<void>('POST', '/api/setup', { user, password }),
  logout: () => call<void>('POST', '/api/logout'),
  day: (day: string) => call<Day>('GET', `/api/days/${day}`),
  add: (entry: EntryInput) => call<Entry>('POST', '/api/entries', entry),
  update: (id: number, entry: EntryInput) => call<Entry>('PUT', `/api/entries/${id}`, entry),
  remove: (id: number) => call<void>('DELETE', `/api/entries/${id}`),
  suggestions: (today: string, q = '') => call<Entry[]>('GET', `/api/suggestions?${new URLSearchParams({ today, q })}`),
  setGoal: ({ valid_from, ...goal }: Goal) => call<Goal>('PUT', `/api/goals/${valid_from}`, goal),
  history: (today: string, days: number) => call<History>('GET', `/api/history?today=${today}&days=${days}`),
  /** An empty model means that estimates are not configured on the server. */
  ai: () => call<{ model: string }>('GET', '/api/ai'),
  model: () => call<ModelSettings>('GET', '/api/admin/ai'),
  saveModel: (proposal: ModelProposal) => call<void>('PUT', '/api/admin/ai', proposal),
  removeModel: () => call<void>('DELETE', '/api/admin/ai'),
  testModel: (proposal: ModelProposal) => call<ModelListed>('POST', '/api/admin/ai/test', proposal),
  usage: (today: string, days: number) => call<UsageReport>('GET', `/api/admin/usage?today=${today}&days=${days}`),
  estimate: (form: FormData, signal: AbortSignal) => call<Estimate>('POST', '/api/estimates', form, signal),
  /** Reads an export in, or with look only says what it would add. */
  importData: (file: Blob, look: boolean) => call<Imported>('POST', `/api/import${look ? '?check=1' : ''}`, file),
  /** The form carries the photo of a barcode or its number. product is null where the database has none. */
  product: (form: FormData, signal: AbortSignal) => call<{ code: string; product: Product | null }>('POST', '/api/products', form, signal),
  addWorkout: (workout: WorkoutInput) => call<Workout>('POST', '/api/workouts', workout),
  updateWorkout: (id: number, workout: WorkoutInput) => call<Workout>('PUT', `/api/workouts/${id}`, workout),
  /** Adds what was done next to a workout that is already there. An empty name keeps its title. */
  extendWorkout: (id: number, addition: { sets: WorkoutSet[]; name: string; estimate?: WorkoutEstimate; ended?: string }) =>
    call<Workout>('POST', `/api/workouts/${id}/sets`, addition),
  /** Makes one workout part of another one of the same day. An empty name keeps the title of that one. */
  joinWorkout: (id: number, into: number, name: string) => call<Workout>('POST', `/api/workouts/${id}/join`, { into, name }),
  removeWorkout: (id: number) => call<void>('DELETE', `/api/workouts/${id}`),
  /** Workouts up to a day to be repeated, the latest one of each title, newest first. A query looks through titles and exercises. */
  recentWorkouts: (today: string, q = '') => call<Workout[]>('GET', `/api/workouts?${new URLSearchParams({ today, q })}`),
  trained: (today: string, days: number) => call<Trained>('GET', `/api/training?today=${today}&days=${days}`),
  progress: (exercise: string, today: string, days: number) => call<Progress>('GET', `/api/progress?${new URLSearchParams({ exercise, today, days: String(days) })}`),
  /** The sets of exactly this exercise in the latest workout before the day; empty if it was never done. */
  lastTime: (today: string, exercise: string) => call<Exercise[]>('GET', `/api/exercises?${new URLSearchParams({ today, q: exercise, last: '1' })}`),
  exercises: (today: string, q = '') => call<Exercise[]>('GET', `/api/exercises?${new URLSearchParams({ today, q })}`),
  estimateWorkout: (form: FormData, signal: AbortSignal) => call<WorkoutEstimate>('POST', '/api/workout-estimates', form, signal),
}

/** Copies only what the server accepts for a new or changed entry. */
export const toInput = (e: Entry, day = e.day, time = e.time): EntryInput => ({
  day, time, name: e.name, amount: e.amount, unit: e.unit,
  kcal: e.kcal, protein: e.protein, carbs: e.carbs, sugar: e.sugar, fat: e.fat, caffeine: e.caffeine, source: e.source,
})
