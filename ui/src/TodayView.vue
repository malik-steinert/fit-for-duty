<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type Day, type Entry, type Measurement, type Series, type Workout } from './api'
import { bmi, curve, formatReading, formatValue } from './body'
import DayBar from './DayBar.vue'
import { needSure, readBalance, sureWord } from './energy'
import { dayDate, dayName, formatGrams, formatKcal, formatMg, formatOne, today } from './format'
import GoalSheet from './GoalSheet.vue'
import { t } from './i18n'
import { meals, unitsLine, type CarbUnit } from './insulin'
import { certainty, exerciseLines, summary } from './training'

const props = defineProps<{ version: number; bodyHeight: number | null; carbUnit: '' | CarbUnit }>()
const day = defineModel<string>('day', { required: true })
defineEmits<{ move: [step: number]; edit: [entry: Entry]; editWorkout: [workout: Workout]; editMeasurement: [measurement: Measurement]; logBody: []; account: []; changed: [] }>()

const trendDays = 30
const data = ref<Day | null>(null)
/** The weights of the days up to this one, for the small curve next to the weight of the day. */
const trend = ref<Series | null>(null)
const error = ref('')
const editingGoal = ref(false)
let request = 0

watch(
  [day, () => props.version],
  async () => {
    const mine = ++request // a slow answer for a day already left must not win
    try {
      const loaded = await api.day(day.value)
      if (mine !== request) return
      data.value = loaded
      error.value = ''
      // The curve is an extra: without it the weight still stands there.
      const weighed = loaded.measurements.some((measurement) => measurement.kind === 'weight')
      const series = weighed ? await api.measurements('weight', day.value, trendDays).catch(() => null) : null
      if (mine === request) trend.value = series
    } catch (e) {
      if (mine === request) error.value = (e as Error).message
    }
  },
  { immediate: true },
)

const left = computed(() => (data.value?.goal ? Math.round(data.value.goal.kcal - data.value.total.kcal) : null))
const nutrients = computed(() => {
  const { total, goal } = data.value!
  return [
    { name: t.common.protein, value: total.protein, missing: total.missing_protein, goal: goal?.protein, unit: 'g' },
    { name: t.common.carbs, value: total.carbs, missing: total.missing_carbs, goal: goal?.carbs, unit: 'g' },
    { name: t.common.fat, value: total.fat, missing: total.missing_fat, goal: goal?.fat, unit: 'g' },
    { name: t.common.sugar, value: total.sugar, missing: total.missing_sugar, goal: null, unit: 'g' },
    { name: t.common.caffeine, value: total.caffeine, missing: total.missing_caffeine, goal: null, unit: 'mg' },
  ]
})
/** What was eaten, meal by meal, each with its units for insulin. Without that choice it is one list, as it was. */
const eaten = computed(() => {
  const entries = data.value?.entries ?? []
  return (props.carbUnit ? meals(entries) : [entries]).map((meal) => ({ entries: meal, units: unitsLine(meal, props.carbUnit) }))
})
type Burn = Parameters<typeof certainty>[0]
/** How sure a burned value is, in a word. */
const sure = (burned: Burn) => sureWord(certainty(burned))
const sureLong = (burned: Burn) => ({ exact: '', about: t.day.estimated, atLeast: t.common.atLeast })[certainty(burned)]
/** Eaten against what the day cost, once that is known. */
const standing = computed(() => (data.value && data.value.balance !== null ? readBalance(data.value.balance, data.value.need) : null))
const missing = computed(() => data.value?.need.missing ?? [])

/** The last weight of the day stands large. Everything else that was measured on it is listed below, in the order of the clock. */
const weight = computed(() => data.value?.measurements.findLast((measurement) => measurement.kind === 'weight') ?? null)
const measured = computed(() => data.value?.measurements.filter((measurement) => measurement !== weight.value) ?? [])
const height = 44
const spark = computed(() => {
  const days = trend.value?.days ?? []
  const { points } = curve(days, height, 2)
  return points.length > 1 ? { width: days.length, points: points.map((p) => `${p.x},${p.y}`).join(' ') } : null
})
</script>

<template>
  <header class="days">
    <button type="button" class="step" :aria-label="t.day.previous" @click="$emit('move', -1)">‹</button>
    <label>
      <strong>{{ dayName(day) }}</strong> <span>{{ dayDate(day) }}</span>
      <input type="date" :value="day" :aria-label="t.day.pick"
        @click="(e) => (e.target as HTMLInputElement).showPicker?.()"
        @change="(e) => (day = (e.target as HTMLInputElement).value || today())" />
    </label>
    <button type="button" class="step" :aria-label="t.day.next" :disabled="day >= today()" @click="$emit('move', 1)">›</button>
  </header>

  <p v-if="error" class="error" role="alert">{{ error }} <button type="button" @click="$emit('changed')">{{ t.common.retry }}</button></p>

  <div v-if="data" class="columns">
    <div class="col">
      <section class="card food" aria-labelledby="energy">
        <div class="cap">
          <h2 id="energy">{{ t.history.energy }}</h2>
          <button type="button" class="quiet" @click="editingGoal = true">{{ data.goal ? t.day.goal(formatKcal(data.goal.kcal)) : t.day.setGoal }}</button>
        </div>
        <h1 v-if="left === null">{{ formatKcal(data.total.kcal) }} <small>{{ t.day.eaten }}</small></h1>
        <h1 v-else-if="left >= 0">{{ formatKcal(left) }} <small>{{ t.day.left }}</small></h1>
        <h1 v-else>{{ formatKcal(-left) }} <small>{{ t.day.over }}</small></h1>

        <DayBar :entries="data.entries" :goal="data.goal?.kcal ?? null" />
        <p v-if="data.goal" class="ends">{{ t.day.ofGoal(formatKcal(data.total.kcal), formatKcal(data.goal.kcal)) }}</p>

        <!-- Eaten against what the day cost, each with how sure it is. Without a known need only the workouts stand there. -->
        <template v-if="data.need.kcal !== null && data.need.everyday !== null">
          <dl class="trio">
            <div class="food"><dt>{{ t.day.eatenTitle }}</dt><dd>{{ formatKcal(data.total.kcal) }}</dd></div>
            <div class="net"><dt>{{ t.day.need }}</dt><dd><small>{{ sureWord(needSure(data.need)) }}</small> {{ formatKcal(data.need.kcal) }}</dd></div>
            <div v-if="standing" class="net"><dt>{{ t.day[standing.kind] }}</dt><dd><small>{{ sureWord(standing.how) }}</small> {{ formatKcal(standing.kcal) }}</dd></div>
          </dl>
          <p class="hint">{{ t.day.needOf(formatKcal(data.need.everyday), data.burned.kcal === null ? null : `${sure(data.burned)} ${formatKcal(data.burned.kcal)}`.trim()) }}</p>
        </template>
        <dl v-else-if="data.burned.workouts" class="trio">
          <div class="food"><dt>{{ t.day.eatenTitle }}</dt><dd>{{ formatKcal(data.total.kcal) }}</dd></div>
          <div class="train">
            <dt>{{ t.common.workout }}</dt>
            <dd v-if="data.burned.kcal === null"><small>{{ t.common.unknown }}</small></dd>
            <dd v-else><small v-if="sure(data.burned)" :title="sureLong(data.burned)">{{ sure(data.burned) }}</small> {{ formatKcal(data.burned.kcal) }}</dd>
          </div>
        </dl>
        <p v-if="missing.length" class="hint">
          {{ t.day.needMissing(missing.map((what) => t.day.missing[what]).join(', ')) }}
          <button v-if="missing.includes('weight')" type="button" class="quiet" @click="$emit('logBody')">{{ t.day.logWeight }}</button>
          <button v-if="missing.includes('born') || missing.includes('sex')" type="button" class="quiet" @click="$emit('account')">{{ t.day.toAccount }}</button>
        </p>
        <p v-if="data.burned.needs === 'end'" class="hint">{{ t.day.needsEnd }}</p>

        <dl v-if="data.entries.length" class="nutrients">
          <div v-for="n in nutrients" :key="n.name">
            <dt>{{ n.name }}</dt>
            <dd>
              <template v-if="n.value === null">{{ t.common.unknown }}</template>
              <template v-else>
                <b>{{ n.missing ? `${t.common.atLeast} ` : '' }}{{ `${n.unit === 'mg' ? formatMg(n.value) : formatGrams(n.value)}\u00a0${n.unit}` }}</b>
                <wbr /><span v-if="n.goal">{{ ` ${t.day.of(formatGrams(n.goal))}` }}</span>
              </template>
            </dd>
          </div>
        </dl>
      </section>

      <section v-if="data.measurements.length" class="card body" aria-labelledby="measured">
        <div class="cap"><h2 id="measured">{{ t.common.body }}</h2><time v-if="weight">{{ weight.time }}</time></div>
        <button v-if="weight" type="button" class="weight" @click="$emit('editMeasurement', weight)">
          <span>
            <b>{{ formatValue('weight', weight.value) }} <small>{{ t.body.kinds.weight.unit }}</small></b>
            <small>
              <template v-if="bmi(weight.value, bodyHeight) !== null">{{ t.body.bmi(formatOne(bmi(weight.value, bodyHeight)!)) }}</template>
              <template v-if="bmi(weight.value, bodyHeight) !== null && trend && trend.change !== null"> · </template>
              <template v-if="trend && trend.change !== null">{{ t.body.change(formatOne(Math.abs(trend.change)), Math.round(trend.change * 10), trendDays, t.body.kinds.weight.unit) }}</template>
            </small>
          </span>
          <svg v-if="spark" :viewBox="`0 0 ${spark.width} ${height}`" preserveAspectRatio="none" aria-hidden="true"><polyline class="curve" :points="spark.points" /></svg>
        </button>
        <ol v-if="measured.length" class="ledger">
          <li v-for="measurement in measured" :key="measurement.id">
            <button type="button" @click="$emit('editMeasurement', measurement)">
              <time>{{ measurement.time }}</time>
              <span>{{ t.body.kinds[measurement.kind].name }}</span>
              <b>{{ formatReading(measurement) }}</b>
            </button>
          </li>
        </ol>
      </section>
    </div>

    <div class="col">
      <section class="card food" aria-labelledby="ledger">
        <div class="cap"><h2 id="ledger">{{ t.day.eatenTitle }}</h2><span v-if="data.entries.length">{{ formatKcal(data.total.kcal) }} kcal</span></div>
        <ol v-if="data.entries.length" class="ledger">
          <template v-for="meal in eaten" :key="meal.entries[0].id">
            <li v-for="entry in meal.entries" :key="entry.id">
              <button type="button" @click="$emit('edit', entry)">
                <time>{{ entry.time }}</time>
                <span>{{ entry.name }} <small v-if="entry.amount">{{ formatGrams(entry.amount) }} {{ entry.unit }}</small></span>
                <b><abbr v-if="entry.source === 'ai'" :title="t.day.estimated">{{ t.day.estimatedShort }}</abbr> {{ formatKcal(entry.kcal) }}</b>
              </button>
            </li>
            <li v-if="meal.units" class="units"><span>{{ meal.entries.length > 1 ? t.insulin.together(meal.entries.length) : '' }}</span><b>{{ meal.units }}</b></li>
          </template>
        </ol>
        <p v-else class="empty">{{ t.day.nothing }}</p>
      </section>

      <section v-if="data.workouts.length" class="card train" aria-labelledby="trained">
        <div class="cap">
          <h2 id="trained">{{ t.day.workouts }}</h2>
          <span v-if="data.burned.kcal !== null"><small v-if="sure(data.burned)">{{ sure(data.burned) }}</small> {{ formatKcal(data.burned.kcal) }} kcal</span>
        </div>
        <ol class="ledger">
          <li v-for="workout in data.workouts" :key="workout.id">
            <button type="button" @click="$emit('editWorkout', workout)">
              <time>{{ workout.time }}</time>
              <span>{{ workout.name }} <small class="under">{{ summary(workout) }}</small></span>
              <b v-if="workout.burned && workout.burned.kcal !== null">
                <abbr v-if="sure(workout.burned)" :title="sureLong(workout.burned)">{{ sure(workout.burned) }}</abbr>
                {{ formatKcal(workout.burned.kcal) }}
              </b>
            </button>
            <ul v-if="exerciseLines(workout).length" class="exercises">
              <li v-for="line in exerciseLines(workout)" :key="line.exercise">{{ line.exercise }} <small>{{ line.sets }}</small></li>
            </ul>
          </li>
        </ol>
      </section>
    </div>
  </div>

  <GoalSheet v-if="editingGoal" :day="day" :goal="data?.goal ?? null" @close="editingGoal = false"
    @saved="((editingGoal = false), $emit('changed'))" />
</template>
