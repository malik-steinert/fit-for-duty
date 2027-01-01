<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type BodyKind, type BodyLimits, type Series } from './api'
import { bmi, formatReading, formatValue, meanReading, shapes, waistToHeight } from './body'
import CurveChart from './CurveChart.vue'
import { dayDate, dayName, dayShort, formatCount, formatOne, formatPlain, today } from './format'
import { t } from './i18n'

/** One kind of measurement over the period, chosen from all there are. The choice stays on this device. */
const props = defineProps<{ version: number; range: number; bodyHeight: number | null; kinds: BodyLimits[] }>()
defineEmits<{ open: [day: string] }>()

const remembered = localStorage.getItem('ffd-body-shown')
const kind = ref<BodyKind>(props.kinds.find((known) => known.kind === remembered)?.kind ?? 'weight')
const data = ref<Series | null>(null)
const picked = ref(-1)
const error = ref('')
let request = 0

watch(
  [kind, () => props.range, () => props.version],
  async () => {
    const mine = ++request
    localStorage.setItem('ffd-body-shown', kind.value)
    try {
      const loaded = await api.measurements(kind.value, today(), props.range)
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

const days = computed(() => data.value?.days ?? [])
const day = computed(() => days.value[picked.value])
/** The number a value leads to with the height: the BMI of a weight, the share of the height a waist has. */
function derived(shown: BodyKind, value: number) {
  if (shown === 'weight' && bmi(value, props.bodyHeight) !== null) return t.body.bmi(formatOne(bmi(value, props.bodyHeight)!))
  if (shown === 'waist' && waistToHeight(value, props.bodyHeight) !== null) return t.body.ratio(formatPlain(Math.round(waistToHeight(value, props.bodyHeight)! * 100) / 100))
  return ''
}
/** What the period says about the value in a sentence. */
const said = computed(() => {
  const series = data.value!
  if (shapes[series.kind].says === 'mean') return series.mean === null ? t.body.noneInPeriod : t.body.mean(meanReading(series.kind, series.mean, series.mean_lower), series.measured)
  if (series.change === null) return t.body.changeUnknown
  return t.body.change(formatValue(series.kind, Math.abs(series.change)), Math.round(series.change * 10), props.range, t.body.kinds[series.kind].unit)
})
const heightHint = computed(() => (props.bodyHeight !== null ? '' : kind.value === 'weight' ? t.body.heightMissing : kind.value === 'waist' ? t.body.ratioMissing : ''))
/** The lines of the chart are named in whole numbers where readings are whole numbers. */
const lineName = (value: number) => (shapes[kind.value].one ? formatOne(value) : formatCount(Math.round(value)))
</script>

<template>
  <p v-if="error" class="error" role="alert">{{ error }}</p>

  <section class="card body" :aria-label="t.common.body">
    <label class="field shown">
      <select v-model="kind" :aria-label="t.body.shown"><option v-for="known in kinds" :key="known.kind" :value="known.kind">{{ t.body.kinds[known.kind].name }}</option></select>
    </label>
    <p v-if="data && data.kind === kind && !data.latest" class="empty">{{ t.body.empty }}</p>
    <template v-else-if="data?.latest && data.kind === kind">
      <div class="cap"><h2>{{ t.body.latest }}</h2><span>{{ dayName(data.latest.day) }}, {{ dayShort(data.latest.day) }}</span></div>
      <h1>{{ formatValue(kind, data.latest.value) }}<template v-if="data.latest.lower != null">/{{ formatValue(kind, data.latest.lower) }}</template> <small>{{ t.body.kinds[kind].unit }}</small></h1>
      <p class="hint"><template v-if="derived(kind, data.latest.value)">{{ derived(kind, data.latest.value) }} · </template>{{ said }}</p>
      <p v-if="heightHint" class="hint">{{ heightHint }}</p>
      <!-- The chart shows at least a span that fits the kind, so that the ups and downs of a week do not look like a fall. -->
      <CurveChart v-model:picked="picked" :days="days" :least="shapes[kind].least" :label="t.body.chart(t.body.kinds[kind].name)" :format="lineName" />
    </template>
  </section>

  <section v-if="day && data?.latest && data.kind === kind" class="card picked-day" aria-live="polite">
    <p>
      <strong>{{ dayName(day.day) }}</strong> <span>{{ dayDate(day.day) }}</span><br />
      <template v-if="day.value !== null">{{ formatReading({ kind, value: day.value, lower: day.lower }) }}<template v-if="derived(kind, day.value)">, {{ derived(kind, day.value) }}</template></template>
      <template v-else>{{ t.body.notMeasured }}</template>
    </p>
    <button type="button" class="quiet" @click="$emit('open', day.day)">{{ t.history.open }}</button>
  </section>
</template>
