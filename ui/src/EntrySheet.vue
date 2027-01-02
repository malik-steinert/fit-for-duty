<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import AIEstimate from './AIEstimate.vue'
import { api, type Entry, type EntryInput, type Estimate, type Product } from './api'
import BarcodeLookup from './BarcodeLookup.vue'
import { formatGrams, formatKcal, now, parseNumber, scale, today, toField, type Portion } from './format'
import { t } from './i18n'
import { unitsLine, type CarbUnit } from './insulin'
import KindSwitch, { type Kind } from './KindSwitch.vue'
import ModeSwitch, { type Mode } from './ModeSwitch.vue'
import { amountsOf, labelPortion } from './product'
import RepeatPicker, { type Earlier } from './RepeatPicker.vue'
import Sheet from './Sheet.vue'

const props = defineProps<{ day: string; entry: Entry | null; model: string; products: boolean; carbUnit: '' | CarbUnit; save: (input: EntryInput) => Promise<void> }>()
const emit = defineEmits<{ close: []; remove: [entry: Entry]; pick: [kind: Kind] }>()

const nutrients = ['kcal', 'protein', 'carbs', 'sugar', 'fat', 'caffeine'] as const
const typed = () => Object.fromEntries(nutrients.map((key) => [key, parseNumber(form[key])])) as Omit<Portion, 'amount'>
const start = props.entry
const form = reactive({
  day: start?.day ?? props.day,
  time: start?.time ?? (props.day === today() ? now() : '12:00'),
  name: start?.name ?? '',
  amount: toField(start?.amount ?? null),
  unit: start?.unit ?? ('g' as 'g' | 'ml'),
  kcal: toField(start?.kcal ?? null),
  protein: toField(start?.protein ?? null),
  carbs: toField(start?.carbs ?? null),
  sugar: toField(start?.sugar ?? null),
  fat: toField(start?.fat ?? null),
  caffeine: toField(start?.caffeine ?? null),
})
/** The units for insulin of what stands in the fields, for those who asked for them: they follow while somebody types. */
const units = computed(() => unitsLine([typed()], props.carbUnit))
/** Values that belong together; changing the amount scales from here, so rounding never adds up. */
const base = ref<Portion | null>(start?.amount ? start : null)
const error = ref('')
const busy = ref(false)
const source = ref(start?.source ?? 'manual')
const estimate = ref<Estimate>()

/** A product was looked up; the form shows whatever came of it. */
const looked = ref(false)

/** The ways this server offers: a model for photo and description, a product database for barcodes. */
const modes = computed<Mode[]>(() => [...(props.model ? (['photo', 'text'] as const) : []), ...(props.products ? (['barcode'] as const) : []), 'manual'])
const chosen = ref<Mode>((localStorage.getItem('ffd-mode') as Mode) ?? 'photo')
/** When correcting an entry there is nothing to choose. What was chosen once and is not on offer gives way to the first that is. */
const mode = computed<Mode>(() => (start ? 'manual' : modes.value.includes(chosen.value) ? chosen.value : props.model ? 'photo' : 'manual'))

function setMode(next: Mode) {
  if (next === mode.value) return
  chosen.value = next
  localStorage.setItem('ffd-mode', next)
  error.value = ''
  looked.value = false
  if (next !== 'manual') estimate.value = undefined // hides the values until there is a new proposal
}

/** Earlier meals, the latest first. Typing looks through everything that was ever logged. */
async function searchEarlier(query: string): Promise<Earlier<Entry>[]> {
  const found = await api.suggestions(form.day, query)
  return found.map((food) => ({
    id: food.id,
    title: food.name,
    detail: `${food.amount ? `${formatGrams(food.amount)} ${food.unit} · ` : ''}${formatKcal(food.kcal)} kcal`,
    item: food,
  }))
}
function repeat(food: Entry) {
  choose(food)
  error.value = ''
  chosen.value = 'manual' // shows the form; the remembered way of logging stays as it is
}

function choose(food: Entry) {
  form.name = food.name
  form.unit = food.unit
  form.amount = toField(food.amount)
  for (const key of nutrients) form[key] = toField(food[key])
  base.value = food.amount ? food : null
  source.value = food.source
  estimate.value = undefined
}

function takeEstimate(meal: Portion & { name: string }, proposal: Estimate) {
  form.name = meal.name
  form.unit = 'g'
  form.amount = toField(meal.amount)
  for (const key of nutrients) form[key] = toField(meal[key])
  base.value = meal
  source.value = 'ai'
  estimate.value = proposal
}

/** Takes what the label says. Unknown products leave the form empty, to be filled in from the package. */
function takeProduct(product: Product | null) {
  looked.value = true
  error.value = ''
  estimate.value = undefined
  source.value = 'manual' // read off a label, not estimated
  if (!product) return
  form.name = product.name
  form.unit = product.unit
  base.value = product.kcal === null ? null : labelPortion(product)
  for (const key of nutrients) form[key] = toField(product[key])
  setAmount(amountsOf(product)[0].amount)
}

function setAmount(amount: number) {
  form.amount = toField(amount)
  amountChanged()
}

function amountChanged() {
  const amount = parseNumber(form.amount)
  if (!base.value || !amount || !(amount > 0)) return
  const scaled = scale(base.value, amount)
  for (const key of nutrients) form[key] = toField(scaled[key])
}

/** Hand-typed values become the new basis for the current amount. */
function valueChanged() {
  const amount = parseNumber(form.amount)
  const values = typed()
  base.value = amount && amount > 0 && values.kcal !== null ? { amount, ...values } : null
}

async function submit() {
  const amount = parseNumber(form.amount)
  const { kcal, protein, carbs, sugar, fat, caffeine } = typed()
  const wrong = (n: number | null, low: number, high: number) => n !== null && !(n >= low && n <= high)
  if (!form.name.trim()) return void (error.value = t.entry.nameMissing)
  if (!form.day || !form.time) return void (error.value = t.entry.whenMissing)
  if (kcal === null || wrong(kcal, 0, 20000)) return void (error.value = t.entry.kcalWrong)
  if (wrong(amount, 0.1, 20000)) return void (error.value = t.entry.amountWrong)
  if ([protein, carbs, sugar, fat].some((n) => wrong(n, 0, 2000))) return void (error.value = t.entry.nutrientsWrong)
  if (sugar !== null && carbs !== null && sugar > carbs) return void (error.value = t.entry.sugarWrong)
  if (wrong(caffeine, 0, 5000)) return void (error.value = t.entry.caffeineWrong)
  busy.value = true
  try {
    await props.save({ day: form.day, time: form.time, name: form.name, amount, unit: form.unit, kcal, protein, carbs, sugar, fat, caffeine,
      source: source.value, estimate: estimate.value })
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Sheet :title="start ? t.entry.titleEdit : t.entry.titleNew" @close="emit('close')">
    <KindSwitch v-if="!start" kind="food" @pick="(kind) => emit('pick', kind)" />
    <ModeSwitch v-if="!start && modes.length > 1" :mode="mode" :modes="modes" @pick="setMode" />
    <RepeatPicker v-if="!start" :label="t.entry.repeat" :search="searchEarlier" @pick="repeat" />
    <AIEstimate v-if="!start && model" v-show="mode === 'photo' || mode === 'text'" :mode="mode === 'barcode' ? 'manual' : mode" :model="model" @fill="takeEstimate" @reset="estimate = undefined" />
    <BarcodeLookup v-if="mode === 'barcode'" @found="takeProduct" @amount="setAmount" @reset="looked = false" />
    <form v-if="mode === 'manual' || estimate || looked" novalidate @submit.prevent="submit">
      <div class="card stack">
        <label class="field">{{ t.entry.name }} <input v-model="form.name" maxlength="120" autocomplete="off" /></label>
        <div class="row pair amount-first">
          <label class="field">{{ t.entry.amount }}
            <span class="with-unit">
              <input v-model="form.amount" inputmode="decimal" autocomplete="off" :placeholder="t.entry.open" @input="amountChanged" />
              <select v-model="form.unit" :aria-label="t.entry.unit"><option>g</option><option>ml</option></select>
            </span>
          </label>
          <label class="field">{{ t.entry.kcal }} <input v-model="form.kcal" inputmode="decimal" autocomplete="off" @input="valueChanged" /></label>
        </div>
        <p v-if="base" class="hint">{{ t.entry.scales }}</p>
        <div class="row">
          <label class="field">{{ t.common.protein }} <input v-model="form.protein" inputmode="decimal" autocomplete="off" placeholder="g" @input="valueChanged" /></label>
          <label class="field">{{ t.common.carbs }} <input v-model="form.carbs" inputmode="decimal" autocomplete="off" placeholder="g" @input="valueChanged" /></label>
          <label class="field">{{ t.common.fat }} <input v-model="form.fat" inputmode="decimal" autocomplete="off" placeholder="g" @input="valueChanged" /></label>
        </div>
        <p v-if="units" class="hint units">{{ units }}</p>
        <div class="row pair">
          <label class="field">{{ t.common.sugar }} <input v-model="form.sugar" inputmode="decimal" autocomplete="off" placeholder="g" @input="valueChanged" /></label>
          <label class="field">{{ t.entry.caffeine }} <input v-model="form.caffeine" inputmode="decimal" autocomplete="off" @input="valueChanged" /></label>
        </div>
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
