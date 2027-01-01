<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type BodyLimits, type History } from './api'
import { carried, remember } from './carry'
import { gridLines } from './body'
import BodyHistory from './BodyHistory.vue'
import ExerciseHistory from './ExerciseHistory.vue'
import TrainingHistory from './TrainingHistory.vue'
import { needSure, readBalance, sureWord } from './energy'
import { certainty } from './training'
import { dayDate, dayName, dayShort, formatKcal, today, weekdayShort } from './format'
import { t } from './i18n'

const props = defineProps<{ version: number; bodyHeight: number | null; bodyKinds: BodyLimits[] }>()
defineEmits<{ open: [day: string] }>()

const ranges = [7, 30, 90]
// A page that loaded itself again after an update shows the range the one before showed, see carry.ts.
const range = ref(carried('range', (value): value is number => ranges.includes(value as number)) ?? 7)
watch(range, (days) => remember('range', days), { immediate: true })
type View = 'energy' | 'training' | 'body'
const remembered = localStorage.getItem('ffd-history') as View
const shown = ref<View>(['training', 'body'].includes(remembered) ? remembered : 'energy')
function show(view: View) {
  shown.value = view
  localStorage.setItem('ffd-history', view)
}
const data = ref<History | null>(null)
const picked = ref(-1)
const error = ref('')
let request = 0

watch(
  [range, () => props.version, shown],
  async () => {
    if (shown.value !== 'energy') return
    const mine = ++request
    try {
      const loaded = await api.history(today(), range.value)
      if (mine !== request) return
      data.value = loaded
      picked.value = loaded.days.length - 1
      error.value = ''
    } catch (e) {
      if (mine === request) error.value = (e as Error).message
    }
  },
  { immediate: true },
)

const height = 100
const days = computed(() => data.value?.days ?? [])
const top = computed(() => Math.max(1, ...days.value.flatMap((d) => [d.total?.kcal ?? 0, d.goal ?? 0])) * 1.08)
const y = (kcal: number) => height - (kcal / top.value) * height
const day = computed(() => days.value[picked.value])
const standing = computed(() => (day.value && day.value.balance !== null ? readBalance(day.value.balance, day.value.need) : null))
const change = computed(() => {
  const h = data.value
  return h && h.average !== null && h.previous_average !== null ? Math.round(h.average - h.previous_average) : null
})
/** The goal is named at its line while it was the same on all days; a goal that changed has no single place. */
const goal = computed(() => {
  const goals = new Set(days.value.flatMap((d) => (d.goal ? [d.goal] : [])))
  return goals.size === 1 ? [...goals][0] : null
})
/** Round values for the lines behind the bars, without those that would sit on the label of the goal. */
const lines = computed(() => gridLines(top.value).filter((value) => goal.value === null || Math.abs(y(value) - y(goal.value)) > 12))
/** Label the ends and the middle; a full week has room for every weekday. */
const ticks = computed(() =>
  range.value === 7
    ? days.value.map((d) => (d.day === today() ? t.common.todayShort : weekdayShort(d.day)))
    : [0, Math.floor((days.value.length - 1) / 2), days.value.length - 1].map((i) => dayShort(days.value[i].day)),
)

function pick(event: PointerEvent) {
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const index = Math.floor(((event.clientX - box.left) / box.width) * days.value.length)
  picked.value = Math.min(days.value.length - 1, Math.max(0, index))
}
const step = (by: number) => (picked.value = Math.min(days.value.length - 1, Math.max(0, picked.value + by)))
</script>

<template>
  <header class="title">{{ t.history.label }}</header>
  <div class="seg what" role="group" :aria-label="t.history.view">
    <button type="button" class="food" :aria-pressed="shown === 'energy'" @click="show('energy')">{{ t.history.energy }}</button>
    <button type="button" class="train" :aria-pressed="shown === 'training'" @click="show('training')">{{ t.common.workout }}</button>
    <button type="button" class="body" :aria-pressed="shown === 'body'" @click="show('body')">{{ t.common.body }}</button>
  </div>
  <div class="seg small" role="group" :aria-label="t.history.period">
    <button v-for="n in ranges" :key="n" type="button" :aria-pressed="range === n" @click="range = n">{{ t.history.days(n) }}</button>
  </div>

  <BodyHistory v-if="shown === 'body'" :version="version" :range="range" :body-height="bodyHeight" :kinds="bodyKinds" @open="(day) => $emit('open', day)" />
  <template v-else-if="shown === 'training'">
    <TrainingHistory :version="version" :range="range" @open="(day) => $emit('open', day)" />
    <ExerciseHistory :version="version" :range="range" @open="(day) => $emit('open', day)" />
  </template>
  <template v-else>
    <p v-if="error" class="error" role="alert">{{ error }}</p>

    <section v-if="data && !days.some((d) => d.total)" class="card food">
      <div class="cap"><h2>{{ t.history.energy }}</h2></div>
      <p class="empty">{{ t.history.empty }}</p>
    </section>

    <template v-else-if="data">
      <section class="card food" :aria-label="t.history.label">
        <div class="cap"><h2>{{ t.history.energy }}</h2></div>
        <p v-if="data.average === null" class="empty">{{ t.history.averageLater }}</p>
        <template v-else>
          <h1>{{ formatKcal(data.average) }} <small>{{ t.history.average }}</small></h1>
          <p class="hint">{{ t.history.summary(data.logged_days, range, change, formatKcal(Math.abs(change ?? 0))) }}</p>
        </template>

        <div class="chart">
          <div class="plot" tabindex="0" role="group" :aria-label="t.history.chart" @pointerdown="pick" @keydown.left.prevent="step(-1)" @keydown.right.prevent="step(1)">
            <svg :viewBox="`0 0 ${days.length} ${height}`" preserveAspectRatio="none" aria-hidden="true">
              <line v-for="value in lines" :key="value" class="grid" x1="0" :x2="days.length" :y1="y(value)" :y2="y(value)" />
              <template v-for="(d, i) in days" :key="d.day">
                <rect v-if="i === picked" class="picked" :x="i" y="0" width="1" :height="height" />
                <rect v-if="d.total" class="bar" :class="{ running: d.day === today() }" :x="i + 0.14" :y="y(d.total.kcal)" width="0.72" :height="height - y(d.total.kcal)" />
                <rect v-if="d.total && d.goal && d.total.kcal > d.goal" class="bar over" :x="i + 0.14" :y="y(d.total.kcal)"
                  width="0.72" :height="y(d.goal) - y(d.total.kcal)" />
                <line v-if="d.goal" class="goal" :x1="i" :x2="i + 1" :y1="y(d.goal)" :y2="y(d.goal)" />
                <rect v-if="d.burned" class="trained" :x="i + 0.3" :y="height - 2.5" width="0.4" height="2.5" />
              </template>
            </svg>
          </div>
          <!-- What the heights mean. The labels lie beside the drawing: inside it they would be stretched with it. -->
          <span v-for="value in lines" :key="value" class="y" aria-hidden="true" :style="{ top: `${y(value)}%` }">{{ formatKcal(value) }}</span>
          <span v-if="goal !== null" class="y is-goal" :style="{ top: `${y(goal)}%` }" :title="t.goal.title">{{ formatKcal(goal) }}</span>
        </div>
        <div class="ticks" :class="{ week: ticks.length > 3 }" aria-hidden="true"><span v-for="(t, i) in ticks" :key="i">{{ t }}</span></div>
        <p v-if="days.some((d) => d.burned)" class="hint legend"><i aria-hidden="true"></i> {{ t.history.legend }}</p>
      </section>

      <section v-if="day" class="card picked-day" aria-live="polite">
        <p>
          <strong>{{ dayName(day.day) }}</strong> <span>{{ dayDate(day.day) }}</span><br />
          <template v-if="day.total">{{ t.history.total(formatKcal(day.total.kcal), day.goal ? formatKcal(day.goal) : null) }}</template>
          <template v-else>{{ t.history.nothing }}</template>
          <template v-if="day.need.kcal !== null">
            <br />{{ t.day.need }}: {{ sureWord(needSure(day.need)) }} {{ formatKcal(day.need.kcal) }} kcal
            <template v-if="standing"><br />{{ t.day[standing.kind] }}: {{ sureWord(standing.how) }} {{ formatKcal(standing.kcal) }} kcal</template>
          </template>
          <template v-else-if="day.burned">
            <br />
            <template v-if="day.burned.kcal === null">{{ t.day.burnedUnknown }}</template>
            <template v-else>{{ t.day.burned(formatKcal(day.burned.kcal), certainty(day.burned)) }}</template>
          </template>
        </p>
        <button type="button" class="quiet" @click="$emit('open', day.day)">{{ t.history.open }}</button>
      </section>
    </template>
  </template>
</template>
