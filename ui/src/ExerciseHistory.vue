<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type Exercise, type Progress } from './api'
import CurveChart from './CurveChart.vue'
import { dayDate, dayName, dayShort, formatPlain, today } from './format'
import { t } from './i18n'
import { axis, reached } from './progress'
import RepeatPicker, { type Earlier } from './RepeatPicker.vue'
import { describeSet } from './training'

const props = defineProps<{ version: number; range: number }>()
defineEmits<{ open: [day: string] }>()

/** The exercise that is shown: the one chosen last on this device, else the one done most recently. */
const exercise = ref(localStorage.getItem('ffd-exercise') ?? '')
const data = ref<Progress | null>(null)
const nothing = ref(false)
const picked = ref(-1)
const error = ref('')
let request = 0

async function search(query: string): Promise<Earlier<Exercise>[]> {
  const found = await api.exercises(today(), query)
  return found.map((known) => ({ id: known.exercise, title: known.exercise, detail: `${dayShort(known.day)} · ${t.workout.sets(known.sets.length)}`, item: known }))
}
function choose(known: Exercise) {
  exercise.value = known.exercise
  localStorage.setItem('ffd-exercise', exercise.value)
}

watch(
  [exercise, () => props.range, () => props.version],
  async () => {
    const mine = ++request
    try {
      if (!exercise.value) {
        const [latest] = await api.exercises(today())
        if (mine !== request) return
        if (!latest) return void (nothing.value = true)
        return void (exercise.value = latest.exercise) // which starts this again
      }
      const loaded = await api.progress(exercise.value, today(), props.range)
      if (mine !== request) return
      data.value = loaded
      nothing.value = false
      picked.value = loaded.days.length - 1
      error.value = ''
    } catch (e) {
      if (mine === request) error.value = (e as Error).message
    }
  },
  { immediate: true },
)

const days = computed(() => data.value?.days ?? [])
const day = computed(() => days.value[picked.value])
const scale = computed(() => axis(data.value?.measure ?? ''))
/** The values as the chart counts them, kilometres instead of metres and minutes instead of seconds. */
const shown = computed(() => days.value.map((d) => ({ day: d.day, value: d.value === null ? null : d.value / scale.value.per })))
const unit = computed(() => (data.value?.measure ? t.progress.units[data.value.measure] : ''))
/** The sets of the chosen day, each in words. */
const told = computed(() => (day.value?.sets ?? []).map(describeSet).filter(Boolean))
/** The lines of the chart lie where the values are, not at round numbers: one decimal is enough to name them. */
const rounded = (value: number) => formatPlain(Math.round(value * 10) / 10)
const isBest = computed(() => !!data.value?.best && data.value.best.day === data.value.latest?.day)
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>

  <!-- Without any workout there is no exercise to show; the card of the workouts above says so. -->
  <template v-if="data && !nothing">
    <h2 class="apart">{{ t.progress.title }}</h2>
    <RepeatPicker :label="data.exercise" :heading="t.progress.choose" :search="search" @pick="choose" />

    <section v-if="!data.latest" class="card train">
      <div class="cap"><h2>{{ data.exercise }}</h2></div>
      <p class="empty">{{ t.progress.never }}</p>
    </section>

    <template v-else>
      <section class="card train" :aria-label="data.exercise">
        <div class="cap"><h2>{{ t.progress.latest }}</h2><span>{{ dayName(data.latest.day) }}, {{ dayShort(data.latest.day) }}</span></div>
        <h1 class="reached">{{ reached(data.measure, data.latest) }}</h1>
        <p class="hint">{{ isBest ? t.progress.isBest : t.progress.best(reached(data.measure, data.best!), dayShort(data.best!.day)) }}</p>
        <CurveChart v-model:picked="picked" :days="shown" :least="scale.least" :label="t.progress.chart" :format="rounded" />
        <p class="hint legend">{{ t.progress.counts(unit) }}</p>
      </section>

      <section v-if="day" class="card picked-day" aria-live="polite">
        <p>
          <strong>{{ dayName(day.day) }}</strong> <span>{{ dayDate(day.day) }}</span><br />
          <template v-if="day.sets.length">
            <span v-for="(text, i) in told" :key="i" class="whole">{{ text }}{{ i < told.length - 1 ? ', ' : '' }}</span>
          </template>
          <template v-else>{{ t.progress.notDone }}</template>
        </p>
        <button type="button" class="quiet" @click="$emit('open', day.day)">{{ t.history.open }}</button>
      </section>
    </template>
  </template>
</template>
