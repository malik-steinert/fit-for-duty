<script setup lang="ts">
import { computed, onUnmounted, ref, shallowRef } from 'vue'
import { api, type Product } from './api'
import { language, t } from './i18n'
import { barcodeSide, shrink } from './photo'
import { amountsOf } from './product'

/**
 * Finds a packaged food by its barcode: from a photo of it, or from the number below it. The photo is read on the
 * server; only the number goes to the product database. What comes back is a proposal, as with a model.
 */
const emit = defineEmits<{ found: [product: Product | null]; amount: [amount: number]; reset: [] }>()

const code = ref('')
const error = ref('')
const running = ref<AbortController | null>(null)
const result = shallowRef<{ code: string; product: Product | null } | null>(null)
/** The camera was opened and no photo came back, see PhotoPicker. */
const noPhoto = ref(false)
const amounts = computed(() => (result.value?.product ? amountsOf(result.value.product) : []))

async function look(form: FormData) {
  const controller = new AbortController()
  running.value = controller
  error.value = ''
  form.append('language', language.value) // products carry their name in several languages
  try {
    result.value = await api.product(form, controller.signal)
    emit('found', result.value.product)
  } catch (e) {
    if (!controller.signal.aborted) error.value = (e as Error).message
  } finally {
    running.value = null
  }
}

async function byPhoto(event: Event) {
  const input = event.target as HTMLInputElement
  const [file] = input.files ?? []
  input.value = '' // choosing the same photo again must fire another event
  noPhoto.value = false
  if (!file) return
  const form = new FormData()
  try {
    form.append('photo', await shrink(file, barcodeSide), 'barcode.jpg')
  } catch (e) {
    return void (error.value = (e as Error).message)
  }
  await look(form)
}

function byNumber() {
  const form = new FormData()
  form.append('code', code.value)
  look(form)
}

function restart() {
  result.value = null
  code.value = ''
  emit('reset')
}

onUnmounted(() => running.value?.abort())
</script>

<template>
  <section class="photo" :aria-label="t.barcode.title">
    <div class="card stack">
      <template v-if="!result">
        <div class="pickers">
          <label class="pick">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6v12" /><path d="M7.5 6v12" /><path d="M10 6v9" /><path d="M13.5 6v9" /><path d="M16.5 6v12" /><path d="M20 6v12" /></svg>
            {{ t.barcode.take }}<input type="file" accept="image/*" capture="environment" :disabled="!!running" @change="byPhoto" @cancel="noPhoto = true" />
          </label>
          <label class="pick">
            <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="5" width="16" height="14" rx="2" /><path d="M4 16l4.5-4.5 3.5 3.5 2.5-2.5L20 17" /><circle cx="15.5" cy="9.5" r="1.3" /></svg>
            {{ t.ask.gallery }}<input type="file" accept="image/*" :disabled="!!running" @change="byPhoto" />
          </label>
        </div>
        <p v-if="noPhoto" class="hint" role="status">{{ t.ask.noPhoto(t.ask.gallery) }}</p>
        <p v-else class="hint">{{ t.barcode.how }}</p>
        <form class="number" novalidate @submit.prevent="byNumber">
          <label class="field">{{ t.barcode.number }}
            <input v-model="code" inputmode="numeric" autocomplete="off" maxlength="20" enterkeyhint="search" />
          </label>
          <button type="submit" :disabled="!code.trim() || !!running">{{ t.barcode.search }}</button>
        </form>
      </template>
      <template v-else-if="result.product">
        <p class="product">
          <b>{{ result.product.name || t.barcode.nameless }}</b>
          <span>{{ t.barcode.code(result.code) }}</span>
        </p>
        <div class="amounts" role="group" :aria-label="t.barcode.amounts">
          <button v-for="one in amounts" :key="one.label" type="button" @click="emit('amount', one.amount)">{{ one.label }}</button>
        </div>
        <p class="hint">{{ result.product.kcal === null ? t.barcode.noValues : t.barcode.check(result.product.unit) }}</p>
      </template>
      <p v-else>{{ t.barcode.unknown(result.code) }}</p>
    </div>

    <template v-if="!result">
      <div v-if="running" class="actions" role="status">
        <p>{{ t.barcode.busy }}</p>
        <button type="button" class="quiet" @click="running.abort()">{{ t.ask.stop }}</button>
      </div>
      <p class="hint">{{ t.barcode.who }}</p>
    </template>
    <button v-else type="button" class="quiet" @click="restart">{{ t.barcode.again }}</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </section>
</template>
