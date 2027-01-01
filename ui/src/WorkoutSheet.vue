<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { api, type Exercise, type SetKind, type Workout, type WorkoutEstimate, type WorkoutInput, type WorkoutSet } from './api'
import AskModel from './AskModel.vue'
import { dayShort, now, parseNumber, today, toField, weekdayShort } from './format'
import { t } from './i18n'
import KindSwitch, { type Kind } from './KindSwitch.vue'
import ModeSwitch, { type Mode } from './ModeSwitch.vue'
import RepeatPicker, { type Earlier } from './RepeatPicker.vue'
import Sheet from './Sheet.vue'
import { asTemplate, before, describeSet, emptyRow, endOf, groupSets, inOrder, kinds, measures, running, sharedNotes, titleAfterAdding, toRow, toSet, type Row } from './training'

const props = defineProps<{
  day: string
  workout: Workout | null
  model: string
  save: (input: WorkoutInput) => Promise<void>
  /** Adds the sets to a workout that is already there; an empty title keeps its own. */
  extend: (workout: Workout, sets: WorkoutSet[], title: string, estimate?: WorkoutEstimate) => Promise<void>
  /** Saves the corrected workout and lets it become part of another one of the same day. */
  join: (input: WorkoutInput, into: Workout, title: string) => Promise<void>
}>()
const emit = defineEmits<{ close: []; remove: [workout: Workout]; pick: [kind: Kind] }>()

type Measure = keyof typeof measures
/** A set as typed. place is where it stood in the workout; a set that was added has none yet. */
type Line = Row & { place: number | null }
/** One exercise with its sets. */
interface Block {
  exercise: string
  kind: SetKind
  rows: Line[]
  /** Fields somebody asked for that the kind does not offer by itself. */
  extra: Measure[]
  found: Exercise[]
  /** The sets of this exercise in the latest workout before this day, to compare with while logging. */
  last: WorkoutSet[]
}
const line = (set: WorkoutSet | null, place: number | null): Line => ({ ...(set ? toRow(set) : emptyRow()), place })
const newBlock = (): Block => ({ exercise: '', kind: 'strength', rows: [line(null, null)], extra: [], found: [], last: [] })
const fromSets = (sets: WorkoutSet[]): Block[] =>
  groupSets(sets).map((block) => ({
    exercise: block.exercise,
    kind: block.kind,
    rows: sharedNotes(block.sets).map((set, i) => line(set, block.places[i])),
    extra: [],
    found: [],
    last: [],
  }))

const start = props.workout
const form = reactive({
  day: start?.day ?? props.day,
  time: start?.time ?? (props.day === today() ? now() : '12:00'),
  ended: start?.ended ?? '',
  name: start?.name ?? '',
  note: start?.note ?? '',
  kcal: toField(start?.kcal ?? null),
})
const blocks = ref<Block[]>(start ? fromSets(start.sets) : [newBlock()])
const error = ref('')
const busy = ref(false)
const source = ref(start?.source ?? 'manual')
const estimate = ref<WorkoutEstimate>()
let request = 0

/**
 * The other workouts of the chosen day. The next exercise of a visit to the gym joins the one that is running; a workout
 * that was logged on its own can be made part of another one afterwards.
 */
const sameDay = ref<Workout[]>([])
const target = ref<number | 'new'>('new')
const joined = computed(() => sameDay.value.find((workout) => workout.id === target.value))
const chosenByHand = ref(false)
watch(
  () => form.day,
  async (day) => {
    try {
      const list = day ? (await api.day(day)).workouts.filter((workout) => workout.id !== start?.id) : []
      if (day !== form.day) return
      sameDay.value = list
      if (start) target.value = joined.value ? target.value : 'new' // an existing workout only moves when somebody says so
      else if (!chosenByHand.value || !joined.value) target.value = running(list, day, today(), now())?.id ?? 'new'
    } catch {
      sameDay.value = [] // without the list everything stays a workout of its own, as before
      target.value = 'new'
    }
  },
  { immediate: true },
)

/** A workout has no barcode; whoever logs food by one starts here with the photo. */
type Way = Exclude<Mode, 'barcode'>
const modes: Way[] = ['photo', 'text', 'manual']
const remembered = (localStorage.getItem('ffd-mode-workout') ?? localStorage.getItem('ffd-mode')) as Way
const chosen = ref<Way>(modes.includes(remembered) ? remembered : 'photo')
/** Without a configured model, and when correcting a workout, there is nothing to choose. */
const mode = computed<Way>(() => (start || !props.model ? 'manual' : chosen.value))

/** Looks up what the exercise of a block was last time. Without an answer there is just nothing to compare with. */
async function recall(block: Block) {
  const name = block.exercise.trim()
  if (!name) return void (block.last = [])
  try {
    const [known] = await api.lastTime(form.day, name)
    if (block.exercise.trim() === name) block.last = known?.sets ?? []
  } catch {
    block.last = []
  }
}
const recallAll = () => blocks.value.forEach(recall)
watch(() => form.day, recallAll, { immediate: true })

function setMode(next: Mode) {
  if (next === mode.value || next === 'barcode') return
  chosen.value = next
  localStorage.setItem('ffd-mode-workout', next) // apart from the way food is logged, which has one more
  error.value = ''
  if (next !== 'manual') estimate.value = undefined // hides the values until there is a new proposal
}

function take(proposal: WorkoutEstimate) {
  form.name = proposal.name
  form.kcal = toField(proposal.kcal)
  blocks.value = fromSets(proposal.sets)
  recallAll()
  source.value = 'ai'
  estimate.value = proposal
}

/** Earlier workouts, each of which can be taken over as a whole and then changed where today differs. */
async function searchEarlier(query: string): Promise<Earlier<Workout>[]> {
  const found = await api.recentWorkouts(form.day, query)
  return found.map((workout) => ({
    id: workout.id,
    title: workout.name,
    detail: t.workout.earlier(weekdayShort(workout.day), dayShort(workout.day), t.workout.exercises(groupSets(workout.sets).length)),
    item: workout,
  }))
}
function repeat(picked: Workout) {
  const again = asTemplate(picked)
  form.name = again.name
  blocks.value = fromSets(again.sets)
  recallAll()
  source.value = 'manual'
  estimate.value = undefined
  error.value = ''
  if (picked.day === form.day) target.value = 'new' // a second round of today's workout, not more of the same one
  chosen.value = 'manual' // shows the form; the remembered way of logging stays as it is
}

/** Completes the name of an exercise while it is typed, with the sets of last time. Nothing is offered unasked. */
async function look(block: Block) {
  const mine = ++request
  if (block.exercise.trim().length < 2) return void (block.found = [])
  try {
    const list = await api.exercises(form.day, block.exercise.trim())
    if (mine !== request) return
    for (const other of blocks.value) other.found = []
    block.found = list.filter((known) => known.exercise !== block.exercise).slice(0, 4)
  } catch {
    block.found = [] // suggestions are a convenience, typing still works
  }
}

function choose(block: Block, known: Exercise) {
  block.exercise = known.exercise
  block.kind = known.kind
  block.rows = known.sets.map((set) => line(set, null))
  block.found = []
  recall(block)
}

const lastTime = (known: Exercise) =>
  `${dayShort(known.day)}: ${known.sets.map(describeSet).filter(Boolean).slice(0, 4).join(', ') || t.workout.sets(known.sets.length)}`

/** The fields of the kind, plus every other one that already holds a value. */
function shown(block: Block) {
  const offers = kinds[block.kind]
  const has = (key: Measure) => block.rows.some((row) => row[key])
  const others = (Object.keys(measures) as Measure[]).filter((key) => !offers.includes(key) && (block.extra.includes(key) || has(key)))
  // Help from a machine stands where the weight would: an assisted pull-up has no weight of its own.
  if (others.includes('assist') && offers.includes('weight')) {
    const rest = others.filter((key) => key !== 'assist')
    return [...offers.flatMap((key) => (key !== 'weight' ? [key] : has('weight') ? ['weight' as const, 'assist' as const] : ['assist' as const])), ...rest]
  }
  return [...offers, ...others]
}
/** What a set was last time stands beside its fields where there are few of them, and below them otherwise. */
const beside = (block: Block) => block.last.length > 0 && shown(block).length <= 2
/** Help from a machine only exists where a weight could be. */
const mayAssist = (block: Block) => kinds[block.kind].includes('weight') && !shown(block).includes('assist')

const addRow = (block: Block) => block.rows.push({ ...block.rows[block.rows.length - 1], note: '', place: null }) // the next set mostly repeats the last

function dropRow(at: number, row: number) {
  const block = blocks.value[at]
  if (block.rows.length > 1) block.rows.splice(row, 1)
  else if (blocks.value.length > 1) blocks.value.splice(at, 1)
  else blocks.value = [newBlock()]
}

const used = ({ place: _, ...typed }: Line) => Object.values(typed).some((value) => value.trim())

async function submit() {
  const kcal = parseNumber(form.kcal)
  if (!form.day || !form.time) return void (error.value = t.entry.whenMissing)
  if (kcal !== null && !(kcal >= 0 && kcal <= 20000)) return void (error.value = t.workout.energyWrong)
  const ended = endOf(form.time, form.ended)
  if (ended === undefined && !(joined.value && !start)) return void (error.value = t.workout.endWrong)
  const placed: { place: number | null; value: WorkoutSet }[][] = []
  for (const block of blocks.value) {
    const rows = block.rows.filter(used)
    if (!block.exercise.trim() && !rows.length) continue // an untouched block is not an exercise
    placed.push([])
    for (const row of rows.length ? rows : [block.rows[0]]) {
      const set = toSet(block.exercise, block.kind, row)
      if (typeof set === 'string') return void (error.value = block.exercise.trim() ? `${block.exercise.trim()}: ${set}` : set)
      placed.at(-1)!.push({ place: row.place, value: set })
    }
  }
  const sets = inOrder(placed)
  if (!sets.length) return void (error.value = t.workout.empty)
  const name = form.name.trim() || (new Set(sets.map((set) => set.exercise)).size === 1 ? sets[0].exercise : t.common.workout)
  busy.value = true
  try {
    const input = { day: form.day, time: form.time, ended: ended ?? null, name, note: form.note.trim(), kcal, source: source.value, sets, estimate: estimate.value }
    if (joined.value && start) await props.join(input, joined.value, titleAfterAdding(joined.value))
    else if (joined.value) await props.extend(joined.value, sets, titleAfterAdding(joined.value), estimate.value)
    else await props.save(input)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Sheet :title="start ? t.workout.titleEdit : t.entry.titleNew" @close="emit('close')">
    <KindSwitch v-if="!start" kind="workout" @pick="(kind) => emit('pick', kind)" />
    <ModeSwitch v-if="!start && model" :mode="mode" :modes="modes" @pick="setMode" />
    <RepeatPicker v-if="!start" :label="t.workout.repeat" :search="searchEarlier" @pick="repeat" />
    <label v-if="sameDay.length" class="field belongs">{{ t.workout.belongsTo }}
      <select v-model="target" @change="chosenByHand = true">
        <option v-for="workout in sameDay" :key="workout.id" :value="workout.id">{{ t.workout.session(workout.time, workout.name) }}</option>
        <option value="new">{{ start ? t.workout.ownSession : t.workout.newSession }}</option>
      </select>
    </label>
    <p v-if="start && joined" class="hint">{{ t.workout.joins }}</p>
    <AskModel v-if="!start && model" v-show="mode !== 'manual'" :mode="mode" :model="model" :send="api.estimateWorkout" :words="t.workoutEstimate"
      @answer="take" @reset="estimate = undefined" />
    <form v-if="mode === 'manual' || estimate" novalidate @submit.prevent="submit">
      <label v-if="!joined || start" class="field">{{ t.workout.title }} <input v-model="form.name" maxlength="120" autocomplete="off" :placeholder="t.workout.titleExample" /></label>

      <fieldset v-for="(block, b) in blocks" :key="b" class="card exercise train">
        <div class="row exercise-name">
          <label class="field">{{ t.workout.exercise }} <input v-model="block.exercise" maxlength="120" autocomplete="off" @input="look(block)" @change="recall(block)" /></label>
          <label class="field">{{ t.workout.kind }}
            <select v-model="block.kind"><option v-for="(_, key) in kinds" :key="key" :value="key">{{ t.kinds[key] }}</option></select>
          </label>
        </div>
        <ul v-if="block.found.length" class="again compact" :aria-label="t.workout.lastTime">
          <li v-for="known in block.found" :key="known.exercise">
            <button type="button" @click="choose(block, known)">
              <span>{{ known.exercise }} <small>{{ lastTime(known) }}</small></span>
            </button>
          </li>
        </ul>
        <div v-for="(row, r) in block.rows" :key="r" class="set" :class="[shown(block).length > 3 ? 'many' : 'few', { compare: beside(block) }]" :style="{ '--fields': shown(block).length }">
          <span class="pip" aria-hidden="true">{{ r + 1 }}</span>
          <label v-for="key in shown(block)" :key="key" class="field">
            <span>{{ t.measures[key] }}</span>
            <input v-model="row[key]" :inputmode="key === 'duration' ? 'text' : 'decimal'" autocomplete="off" :placeholder="key === 'duration' ? 'm:ss' : ''"
              :aria-label="t.workout.field(block.exercise || t.workout.exercise, r + 1, t.measures[key])" />
          </label>
          <p v-if="beside(block)" class="last"><span>{{ t.workout.previously }}</span><em>{{ before(block.last, r) }}</em></p>
          <button type="button" class="quiet drop" :aria-label="t.workout.dropSet(block.exercise || t.workout.exercise, r + 1)" @click="dropRow(b, r)">×</button>
          <p v-if="block.last.length && !beside(block) && before(block.last, r)" class="last line"><span>{{ t.workout.previously }}:</span><em>{{ before(block.last, r) }}</em></p>
          <label v-if="row.note" class="field note"><span>{{ t.workout.note }}</span><input v-model="row.note" maxlength="200" autocomplete="off" /></label>
        </div>
        <div class="more">
          <button type="button" class="quiet" @click="addRow(block)">{{ t.workout.addSet }}</button>
          <button v-if="mayAssist(block)" type="button" class="quiet" @click="block.extra.push('assist')">{{ t.workout.addAssist }}</button>
        </div>
      </fieldset>
      <button type="button" class="quiet more" @click="blocks.push(newBlock())">{{ t.workout.addExercise }}</button>

      <p v-if="joined && !start" class="hint">{{ t.workout.addsTo }}</p>
      <div v-else class="card stack">
        <label class="field">{{ t.common.day }} <input v-model="form.day" type="date" required /></label>
        <div class="row pair">
          <label class="field">{{ t.workout.begin }} <input v-model="form.time" type="time" required /></label>
          <label class="field">{{ t.workout.end }} <input v-model="form.ended" type="time" /></label>
        </div>
        <button v-if="form.day === today() && now() > form.time && form.ended !== now()" type="button" class="quiet more" @click="form.ended = now()">{{ t.workout.endNow }}</button>
        <label class="field">{{ t.workout.energy }}
          <input v-model="form.kcal" inputmode="decimal" autocomplete="off" :placeholder="t.workout.energySource" />
        </label>
        <p class="hint">{{ t.workout.energyNote }}</p>
        <label class="field">{{ t.workout.noteOptional }} <input v-model="form.note" maxlength="500" autocomplete="off" /></label>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="actions">
        <button class="primary" :disabled="busy">{{ t.common.save }}</button>
        <button v-if="start" type="button" class="quiet danger" @click="emit('remove', start)">{{ t.common.remove }}</button>
      </div>
    </form>
  </Sheet>
</template>
