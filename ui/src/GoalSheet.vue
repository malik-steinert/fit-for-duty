<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api, type Goal } from './api'
import { dayDate, dayName, parseNumber, toField } from './format'
import { t } from './i18n'
import Sheet from './Sheet.vue'

const props = defineProps<{ day: string; goal: Goal | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const form = reactive({
  kcal: toField(props.goal?.kcal ?? null),
  protein: toField(props.goal?.protein ?? null),
  carbs: toField(props.goal?.carbs ?? null),
  fat: toField(props.goal?.fat ?? null),
})
const error = ref('')
const busy = ref(false)

async function submit() {
  const [kcal, protein, carbs, fat] = [form.kcal, form.protein, form.carbs, form.fat].map(parseNumber)
  if (kcal === null || !(kcal >= 500 && kcal <= 10000)) return void (error.value = t.goal.kcalRange)
  if ([protein, carbs, fat].some((n) => n !== null && !(n >= 0 && n <= 1000))) return void (error.value = t.goal.grams)
  busy.value = true
  try {
    await api.setGoal({ valid_from: props.day, kcal, protein, carbs, fat })
    emit('saved')
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Sheet :title="t.goal.title" @close="emit('close')">
    <form novalidate @submit.prevent="submit">
      <div class="card stack">
        <p class="hint">{{ t.goal.from(dayName(day), dayDate(day)) }}</p>
        <label class="field">{{ t.goal.energy }} <input v-model="form.kcal" inputmode="decimal" autocomplete="off" autofocus /></label>
        <div class="row">
          <label class="field">{{ t.common.protein }} <input v-model="form.protein" inputmode="decimal" autocomplete="off" placeholder="g" /></label>
          <label class="field">{{ t.common.carbs }} <input v-model="form.carbs" inputmode="decimal" autocomplete="off" placeholder="g" /></label>
          <label class="field">{{ t.common.fat }} <input v-model="form.fat" inputmode="decimal" autocomplete="off" placeholder="g" /></label>
        </div>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="primary" :disabled="busy">{{ t.goal.save }}</button>
    </form>
  </Sheet>
</template>
