<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type Trained } from './api'
import { dayDate, dayName, dayShort, today, weekdayShort } from './format'
import { t } from './i18n'
import { minuteLines, spanText, workoutLine } from './trained'

const props = defineProps<{ version: number; range: number }>()
defineEmits<{ open: [day: string] }>()

const data = ref<Trained | null>(null)
const picked = ref(-1)
const error = ref('')
let request = 0

watch(
  [() => props.range, () => props.version],
  async () => {
    const mine = ++request
    try {
      const loaded = await api.trained(today(), props.range)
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
const day = computed(() => days.value[picked.value])
const minutes = (seconds: number) => seconds / 60
/** Half an hour at least, so that a short walk does not fill the chart. */
const top = computed(() => Math.max(30, ...days.value.map((d) => minutes(d.seconds ?? 0))) * 1.08)
const y = (value: number) => height - (value / top.value) * height
const lines = computed(() => minuteLines(top.value))
/** Label the ends and the middle; a week has room for every weekday. */
const ticks = computed(() =>
  days.value.length <= 8
    ? days.value.map((d) => (d.day === today() ? t.common.todayShort : weekdayShort(d.day)))
    : [0, Math.floor((days.value.length - 1) / 2), days.value.length - 1].map((i) => dayShort(days.value[i].day)),
)
/** What the chart shows; the mark for a workout without an end is explained only where there is one. */
const legend = computed(() => [t.trained.legend, days.value.some((d) => d.seconds === null && d.workouts.length) ? t.trained.legendUntimed : ''].filter(Boolean).join(' '))
const within = (index: number) => Math.min(days.value.length - 1, Math.max(0, index))
function pick(event: PointerEvent) {
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
  picked.value = within(Math.floor(((event.clientX - box.left) / box.width) * days.value.length))
}
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>

  <template v-if="data">
    <section class="card train" :aria-label="t.trained.title">
      <div class="cap"><h2>{{ t.trained.title }}</h2></div>
      <p v-if="!data.workouts" class="empty">{{ t.trained.none(data.previous) }}</p>
      <template v-else>
        <h1>{{ data.workouts }} <small>{{ t.trained.count(data.workouts) }}</small></h1>
        <p class="hint">
          {{ t.trained.summary(data.trained_days, data.seconds ? spanText(data.seconds) : null, data.previous) }}
          <template v-if="data.untimed"> {{ t.trained.untimed(data.untimed) }}</template>
        </p>

        <div class="chart" :class="{ dense: days.length > 31 }">
          <div class="plot" tabindex="0" role="group" :aria-label="t.trained.chart" @pointerdown="pick" @keydown.left.prevent="picked = within(picked - 1)" @keydown.right.prevent="picked = within(picked + 1)">
            <svg :viewBox="`0 0 ${days.length} ${height}`" preserveAspectRatio="none" aria-hidden="true">
              <line v-for="value in lines" :key="value" class="grid" x1="0" :x2="days.length" :y1="y(value)" :y2="y(value)" />
              <template v-for="(d, i) in days" :key="d.day">
                <rect v-if="i === picked" class="picked" :x="i" y="0" width="1" :height="height" />
                <rect v-if="d.seconds !== null" class="bar" :x="i + 0.14" :y="y(minutes(d.seconds))" width="0.72" :height="height - y(minutes(d.seconds))" />
                <!-- A workout without an end has no height to draw, but the day was not a day off. -->
                <rect v-else-if="d.workouts.length" class="trained" :x="i + 0.3" :y="height - 2.5" width="0.4" height="2.5" />
              </template>
            </svg>
          </div>
          <span v-for="value in lines" :key="value" class="y" aria-hidden="true" :style="{ top: `${y(value)}%` }">{{ value }}</span>
        </div>
        <div class="ticks" :class="{ week: ticks.length > 3 }" aria-hidden="true"><span v-for="(tick, i) in ticks" :key="i">{{ tick }}</span></div>
        <p class="hint legend">{{ legend }}</p>
      </template>
    </section>

    <section v-if="day && data.workouts" class="card picked-day" aria-live="polite">
      <p>
        <strong>{{ dayName(day.day) }}</strong> <span>{{ dayDate(day.day) }}</span>
        <template v-for="workout in day.workouts" :key="workout.id"><br /><b>{{ workout.name }}</b><br />{{ workoutLine(workout) }}</template>
        <template v-if="!day.workouts.length"><br />{{ t.trained.rest }}</template>
      </p>
      <button type="button" class="quiet" @click="$emit('open', day.day)">{{ t.history.open }}</button>
    </section>
  </template>
</template>
