<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import AccountMenu from './AccountMenu.vue'
import AccountSheet from './AccountSheet.vue'
import ModelSheet from './ModelSheet.vue'
import { api, toInput, type Entry, type EntryInput, type Measurement, type MeasurementInput, type Session, type Workout, type WorkoutInput } from './api'
import BodySheet from './BodySheet.vue'
import EntrySheet from './EntrySheet.vue'
import { addDays, now, today } from './format'
import HistoryView from './HistoryView.vue'
import { carried, remember } from './carry'
import { noticeBuild } from './fresh'
import { followChoice, t } from './i18n'
import { follower, page } from './live'
import type { Kind } from './KindSwitch.vue'
import LoginView from './LoginView.vue'
import TodayView from './TodayView.vue'
import WorkoutSheet from './WorkoutSheet.vue'

/** #verlauf is what the address was called while the interface spoke German only. */
const atHistory = () => ['#history', '#verlauf'].includes(location.hash)
const view = ref<'day' | 'history'>(atHistory() ? 'history' : 'day')
// A page that loaded itself again after an update opens at the day the one before showed, see carry.ts. Today is not
// handed over: every page begins there anyway, and after midnight it must not be yesterday.
const day = ref(carried('day', (value): value is string => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value) && value <= today()) ?? today())
watch(day, (shown) => remember('day', shown === today() ? undefined : shown), { immediate: true })
const version = ref(0) // bumped after every change so that open views reload
const draft = ref<{ entry: Entry | null } | null>(null)
const training = ref<{ workout: Workout | null } | null>(null)
const measuring = ref<{ measurement: Measurement | null } | null>(null)
const notice = ref<{ text: string; undo?: () => Promise<void> } | null>(null)
const access = ref<'unknown' | 'open' | 'closed'>('unknown')
const session = ref<Session | null>(null)
const account = ref<'account' | 'users' | 'model' | null>(null)
const model = ref('') // who estimates; empty as long as nobody does
let noticeTimer = 0
let lastToday = today()

function show(target: 'day' | 'history') {
  if (view.value !== target) location.hash = target === 'history' ? 'history' : ''
}
const followHash = () => (view.value = atHistory() ? 'history' : 'day')

function openDay(target: string) {
  day.value = target
  show('day')
}

async function enter() {
  try {
    session.value = await api.session()
    followChoice(session.value.language)
  } catch {
    if (access.value === 'closed') return // the server asked for a password, see signedOut
  }
  access.value = 'open' // any other problem is explained by the view itself
  loadModel()
}

/** True where the server says that nobody has an account yet: then the first one is created instead of signing in. */
const firstRun = ref(false)

function signedOut(event?: Event) {
  firstRun.value = event instanceof CustomEvent && event.detail?.first === true
  access.value = 'closed'
  account.value = null
  draft.value = null
  training.value = null
  measuring.value = null
  notice.value = null
}

const signOut = () =>
  attempt(async () => {
    await api.logout()
    signedOut()
  })
const gone = () => signedOut()

/** Opens an empty sheet for food, a workout or the body; only one of them is open at a time. */
function start(kind: Kind) {
  draft.value = kind === 'food' ? { entry: null } : null
  training.value = kind === 'workout' ? { workout: null } : null
  measuring.value = kind === 'body' ? { measurement: null } : null
  if (!model.value) loadModel() // a failed question at the start must not hide the estimates for good
}

async function loadModel() {
  model.value = await api.ai().then((ai) => ai.model, () => model.value) // without it, typing still works
}

/** An app left open overnight must not log breakfast to yesterday. */
function followMidnight() {
  if (document.visibilityState !== 'visible' || access.value !== 'open') return
  if (day.value === lastToday) day.value = today()
  lastToday = today()
  version.value++
  loadModel()
}

/** Something changed on another device or through an access key. Several changes in a row are shown once. */
let elsewhereTimer = 0
function elsewhere() {
  clearTimeout(elsewhereTimer)
  elsewhereTimer = window.setTimeout(async () => {
    if (access.value !== 'open') return
    version.value++ // the views behind a sheet load again; what is being typed in a sheet stays as it is
    if (account.value) return // its forms follow the session, and somebody may be typing in them
    const fresh = await api.session().catch(() => null) // language, height or picture may be what changed
    if (!fresh || account.value) return
    session.value = fresh
    followChoice(fresh.language)
  }, 200)
}

const stream = follower(() => new EventSource('/api/events?page=' + page), {
  build: (served) => noticeBuild(served === '-' ? null : served),
  changed: elsewhere,
})
/** The stream is open while somebody is signed in and looks at the page; a page in the background asks when it is back. */
function followStream() {
  if (access.value === 'open' && document.visibilityState === 'visible') stream.start()
  else stream.stop()
}
watch(access, followStream)

function say(text: string, undo?: () => Promise<void>) {
  clearTimeout(noticeTimer)
  notice.value = { text, undo }
  noticeTimer = window.setTimeout(() => (notice.value = null), 7000)
}

async function attempt(action: () => Promise<void>) {
  try {
    await action()
    version.value++
  } catch (error) {
    say((error as Error).message)
  }
}

const undo = (action: () => Promise<void>) =>
  attempt(async () => {
    await action()
    notice.value = null
  })

const remove = (entry: Entry) =>
  attempt(async () => {
    await api.remove(entry.id)
    draft.value = null
    say(t.nav.removed(entry.name), async () => void (await api.add(toInput(entry))))
  })

const removeWorkout = (workout: Workout) =>
  attempt(async () => {
    await api.removeWorkout(workout.id)
    training.value = null
    const { id: _, ...rest } = workout
    say(t.nav.removed(workout.name), async () => void (await api.addWorkout(rest)))
  })

const removeMeasurement = (measurement: Measurement) =>
  attempt(async () => {
    await api.removeMeasurement(measurement.id)
    measuring.value = null
    const { id: _, ...rest } = measurement
    say(t.nav.removed(t.body.kinds[measurement.kind].name), async () => void (await api.addMeasurement(rest)))
  })

async function saveMeasurement(input: MeasurementInput) {
  const measurement = measuring.value?.measurement
  if (measurement) await api.updateMeasurement(measurement.id, input)
  else await api.addMeasurement(input)
  day.value = input.day
  measuring.value = null
  version.value++
}

async function saveWorkout(input: WorkoutInput) {
  const workout = training.value?.workout
  if (workout) await api.updateWorkout(workout.id, input)
  else await api.addWorkout(input)
  day.value = input.day
  training.value = null
  version.value++
}

/** The next exercise of a visit to the gym joins the workout that is already there. */
async function extendWorkout(workout: Workout, sets: Workout['sets'], name: string, estimate?: WorkoutInput['estimate']) {
  // Adding to a workout of today says that it has lasted until now.
  await api.extendWorkout(workout.id, { sets, name, estimate, ended: workout.day === today() ? now() : undefined })
  day.value = workout.day
  training.value = null
  version.value++
}

/** A workout that was logged on its own is corrected first and then becomes part of another one. */
async function joinWorkout(input: WorkoutInput, into: Workout, name: string) {
  const workout = training.value!.workout!
  await api.updateWorkout(workout.id, input)
  if (input.day === into.day) await api.joinWorkout(workout.id, into.id, name)
  day.value = input.day
  training.value = null
  version.value++
}

async function save(input: EntryInput) {
  const entry = draft.value?.entry
  if (entry) await api.update(entry.id, input)
  else await api.add(input)
  day.value = input.day
  draft.value = null
  version.value++
}

/** The shortcuts of the installed app start right in the sheet they name. An app installed earlier still asks with "eintragen". */
function followShortcut() {
  const query = new URLSearchParams(location.search)
  const wanted = query.get('log') ?? query.get('eintragen')
  if (!wanted) return
  history.replaceState(null, '', location.pathname + location.hash)
  start(wanted === 'workout' || wanted === 'training' ? 'workout' : wanted === 'body' ? 'body' : 'food')
}

/** A page that loaded itself again is at the place the one before was, as soon as there is that much page again. */
function backInPlace() {
  const wanted = carried('scroll', (value): value is number => typeof value === 'number' && value > 0)
  if (!wanted) return
  const began = Date.now()
  const kinds = ['pointerdown', 'wheel', 'touchstart', 'keydown']
  const stop = () => {
    clearInterval(timer)
    for (const kind of kinds) removeEventListener(kind, stop, true)
  }
  const timer = window.setInterval(() => {
    const longEnough = document.documentElement.scrollHeight - innerHeight >= wanted
    if (!longEnough && Date.now() - began < 3000) return // the view is still loading
    scrollTo(0, wanted)
    stop()
  }, 50)
  for (const kind of kinds) addEventListener(kind, stop, { capture: true, passive: true }) // whoever scrolls decides
}

onMounted(() => {
  backInPlace()
  addEventListener('signed-out', signedOut)
  enter().then(followShortcut)
  addEventListener('hashchange', followHash)
  document.addEventListener('visibilitychange', followMidnight)
  document.addEventListener('visibilitychange', followStream)
})
onUnmounted(() => {
  removeEventListener('signed-out', signedOut)
  removeEventListener('hashchange', followHash)
  document.removeEventListener('visibilitychange', followMidnight)
  document.removeEventListener('visibilitychange', followStream)
  stream.stop()
})
</script>

<template>
  <LoginView v-if="access === 'closed'" :first="firstRun" @done="((access = 'unknown'), enter())" />
  <template v-else-if="access === 'open'">
    <main>
      <TodayView
        v-if="view === 'day'"
        v-model:day="day"
        :version="version"
        :body-height="session?.height ?? null"
        :carb-unit="session?.carb_unit ?? ''"
        @move="(step) => (day = addDays(day, step))"
        @edit="(entry) => (draft = { entry })"
        @edit-workout="(workout) => (training = { workout })"
        @edit-measurement="(measurement) => (measuring = { measurement })"
        @log-body="start('body')"
        @account="account = 'account'"
        @changed="version++"
      />
      <HistoryView v-else :version="version" :body-height="session?.height ?? null" :body-kinds="session?.body_kinds ?? []" @open="openDay" />
      <AccountMenu v-if="session" :session="session" :model="model" @account="account = 'account'" @users="account = 'users'" @model="account = 'model'" @sign-out="signOut" />
    </main>

    <div class="notice" role="status" aria-live="polite">
      <p v-if="notice">
        <span>{{ notice.text }}</span>
        <button v-if="notice.undo" type="button" @click="undo(notice.undo)">{{ t.common.undo }}</button>
      </p>
    </div>

    <nav class="dock" :aria-label="t.nav.label">
      <button type="button" :aria-current="view === 'day' ? 'page' : undefined" @click="show('day')">{{ t.nav.day }}</button>
      <button type="button" class="primary" @click="start('food')">{{ t.nav.log }}</button>
      <button type="button" :aria-current="view === 'history' ? 'page' : undefined" @click="show('history')">{{ t.nav.history }}</button>
    </nav>

    <EntrySheet v-if="draft" :day="day" :entry="draft.entry" :model="model" :products="!!session?.products" :carb-unit="session?.carb_unit ?? ''" :save="save" @close="draft = null" @remove="remove" @pick="start" />
    <BodySheet v-if="measuring && session" :day="day" :measurement="measuring.measurement" :kinds="session.body_kinds" :save="saveMeasurement" @close="measuring = null"
      @remove="removeMeasurement" @pick="start" />
    <ModelSheet v-if="account === 'model' && session" @close="account = null" @changed="loadModel" />
    <AccountSheet v-else-if="account && account !== 'model' && session" :session="session" :part="account" @close="account = null" @changed="((version++), enter())" @gone="gone" />
    <WorkoutSheet v-if="training" :day="day" :workout="training.workout" :model="model" :save="saveWorkout" :extend="extendWorkout" :join="joinWorkout" @close="training = null"
      @remove="removeWorkout" @pick="start" />
  </template>
</template>
