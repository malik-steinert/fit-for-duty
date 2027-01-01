<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, type Estimate, type Item } from './api'
import AskModel from './AskModel.vue'
import { formatKcal, parseNumber, scale, sumItems, toField, type Portion } from './format'
import { t } from './i18n'

defineProps<{ mode: 'photo' | 'text' | 'manual'; model: string }>()
const emit = defineEmits<{ fill: [meal: Portion & { name: string }, estimate: Estimate]; reset: [] }>()

const grams = ref('')
const estimate = ref<Estimate | null>(null)
const portions = ref<string[]>([])

const items = computed<Item[]>(() =>
  (estimate.value?.items ?? []).flatMap((item, i) => {
    const amount = parseNumber(portions.value[i])
    if (amount === null || !(amount > 0)) return [] // an emptied field takes the food off the plate
    return [{ name: item.name, grams: amount, ...scale({ ...item, amount: item.grams }, amount), kcal: scale({ ...item, amount: item.grams }, amount).kcal! }]
  }),
)

function fill() {
  if (estimate.value && items.value.length) emit('fill', { name: estimate.value.name, ...sumItems(items.value) }, estimate.value)
}

/** A description can name the amount itself, so the weight only travels with photos. */
function addWeight(form: FormData, withPhotos: boolean) {
  const weight = withPhotos ? parseNumber(grams.value) : null
  if (weight !== null && !(weight >= 1 && weight <= 20000)) return t.food.weightWrong
  if (weight !== null) form.append('grams', String(weight))
}

function take(answer: Estimate) {
  portions.value = answer.items.map((item) => toField(item.grams))
  estimate.value = answer
  fill()
}

function reset() {
  estimate.value = null
  emit('reset')
}
</script>

<template>
  <AskModel :mode="mode" :model="model" :send="api.estimate" :extend="addWeight" :words="t.foodEstimate" @answer="take" @reset="reset">
    <template #more>
      <label class="field">{{ t.food.totalWeight }} <input v-model="grams" inputmode="decimal" autocomplete="off" :placeholder="t.food.ifWeighed" /></label>
    </template>
    <template #default>
      <ul class="items" :aria-label="t.food.items">
        <li v-for="(item, i) in estimate?.items" :key="i">
          <span>{{ item.name }}</span>
          <label><input v-model="portions[i]" inputmode="decimal" autocomplete="off" :aria-label="t.food.itemGrams(item.name)" @input="fill" /> g</label>
          <b>{{ formatKcal(scale({ ...item, amount: item.grams }, parseNumber(portions[i]) || 0).kcal || 0) }}</b>
        </li>
      </ul>
    </template>
  </AskModel>
</template>
