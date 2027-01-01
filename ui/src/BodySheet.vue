<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type { BodyKind, BodyLimits, Measurement, MeasurementInput } from './api'
import { readReading } from './body'
import { formatPlain, now, today, toField } from './format'
import { t } from './i18n'
import KindSwitch, { type Kind } from './KindSwitch.vue'
import Sheet from './Sheet.vue'

/**
 * One value of the body: first what was measured, then the value. A new entry starts with the kind that was logged
 * last on this device; a measurement that is changed keeps its kind.
 */
const props = defineProps<{ day: string; measurement: Measurement | null; kinds: BodyLimits[]; save: (input: MeasurementInput) => Promise<void> }>()
const emit = defineEmits<{ close: []; remove: [measurement: Measurement]; pick: [kind: Kind] }>()

const start = props.measurement
const remembered = localStorage.getItem('ffd-body-kind')
const form = reactive({
  kind: start?.kind ?? props.kinds.find((kind) => kind.kind === remembered)?.kind ?? ('weight' as BodyKind),
  day: start?.day ?? props.day,
  time: start?.time ?? (props.day === today() ? now() : '07:00'),
  value: start ? toField(start.value) : '',
  lower: toField(start?.lower ?? null),
})
const error = ref('')
const busy = ref(false)
const limits = computed(() => props.kinds.find((kind) => kind.kind === form.kind)!)
// A number typed for one kind is none for another.
watch(
  () => form.kind,
  () => {
    form.value = form.lower = ''
    error.value = ''
  },
)

function wrong() {
  const { low, high, lower } = limits.value
  if (lower) return t.body.pairWrong(formatPlain(low), formatPlain(high), formatPlain(lower.low), formatPlain(lower.high))
  return t.body.wrong(formatPlain(low), formatPlain(high), t.body.kinds[form.kind].unit)
}

async function submit() {
  const reading = readReading(limits.value, form.value, form.lower)
  if (!reading) return void (error.value = wrong())
  if (!form.day || !form.time) return void (error.value = t.entry.whenMissing)
  busy.value = true
  try {
    await props.save({ day: form.day, time: form.time, kind: form.kind, ...reading })
    localStorage.setItem('ffd-body-kind', form.kind)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Sheet :title="start ? t.body.titleEdit : t.entry.titleNew" @close="emit('close')">
    <KindSwitch v-if="!start" kind="body" @pick="(kind) => emit('pick', kind)" />
    <form novalidate @submit.prevent="submit">
      <div class="card stack body">
        <label v-if="!start" class="field">{{ t.body.what }}
          <select v-model="form.kind"><option v-for="kind in kinds" :key="kind.kind" :value="kind.kind">{{ t.body.kinds[kind.kind].name }}</option></select>
        </label>
        <div v-if="limits.lower" class="field" role="group" aria-labelledby="pair">
          <span id="pair">{{ t.body.kinds[form.kind].field }}</span>
          <div class="pair-of">
            <input v-model="form.value" inputmode="decimal" autocomplete="off" :placeholder="t.body.upper" :aria-label="t.body.upper" />
            <span aria-hidden="true">/</span>
            <input v-model="form.lower" inputmode="decimal" autocomplete="off" :placeholder="t.body.lower" :aria-label="t.body.lower" />
          </div>
        </div>
        <label v-else class="field">{{ t.body.kinds[form.kind].field }} <input v-model="form.value" inputmode="decimal" autocomplete="off" /></label>
        <div class="row pair">
          <label class="field">{{ t.common.day }} <input v-model="form.day" type="date" required /></label>
          <label class="field">{{ t.common.time }} <input v-model="form.time" type="time" required /></label>
        </div>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="actions">
        <button class="primary" :disabled="busy">{{ t.common.save }}</button>
        <button v-if="start" type="button" class="quiet danger" @click="emit('remove', start)">{{ t.common.remove }}</button>
      </div>
    </form>
  </Sheet>
</template>
