<script setup lang="ts" generic="T extends { model: string; note: string }">
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { language, t } from './i18n'
import type { Messages } from './locales/en'
import PhotoPicker from './PhotoPicker.vue'

/** Photos and a description go to the model, its answer comes back as a proposal. What the answer means is up to the parent. */
const props = defineProps<{
  mode: 'photo' | 'text' | 'manual'
  model: string
  send: (form: FormData, signal: AbortSignal) => Promise<T>
  /** Adds further fields to the request, or returns the sentence that tells what to correct. */
  extend?: (form: FormData, withPhotos: boolean) => string | void
  /** How this kind of question is worded. */
  words: Messages['foodEstimate']
}>()
const emit = defineEmits<{ answer: [answer: T]; reset: [] }>()

const photos = ref<Blob[]>([])
const hint = ref('')
const error = ref('')
const running = ref<AbortController | null>(null)
const answer = shallowRef<T | null>(null)

/** Photos and description stay, only the proposal goes. */
function restart() {
  answer.value = null
  emit('reset')
}
watch(photos, restart) // another photo, another proposal

// The component stays mounted while the mode changes, so that nothing typed or photographed is lost.
watch(
  () => props.mode,
  () => {
    running.value?.abort()
    answer.value = null
    error.value = ''
  },
)

const ready = computed(() => (props.mode === 'photo' ? photos.value.length > 0 : !!hint.value.trim()))

async function ask() {
  const withPhotos = props.mode === 'photo'
  const form = new FormData()
  if (withPhotos) for (const photo of photos.value) form.append('photo', photo, 'photo.jpg')
  if (hint.value.trim()) form.append('hint', hint.value.trim())
  form.append('language', language.value) // the model writes what the person will read
  const problem = props.extend?.(form, withPhotos)
  if (problem) return void (error.value = problem)
  const controller = new AbortController()
  running.value = controller
  error.value = ''
  try {
    answer.value = await props.send(form, controller.signal)
    emit('answer', answer.value)
  } catch (e) {
    if (!controller.signal.aborted) error.value = (e as Error).message
  } finally {
    running.value = null
  }
}

onUnmounted(() => running.value?.abort())
</script>

<!-- One card holds what goes to the model and, after its answer, what came back; the photos stay in place between the two. -->
<template>
  <section class="photo" :aria-label="words.action">
    <div class="card stack">
      <template v-if="mode === 'photo'">
        <PhotoPicker v-model="photos" @problem="(message) => (error = message)" />
        <p v-if="!answer" class="hint">{{ words.photos }}</p>
      </template>
      <template v-if="!answer">
        <template v-if="mode === 'photo'">
          <label class="field">{{ t.ask.description }}
            <input v-model="hint" maxlength="500" autocomplete="off" enterkeyhint="done" :placeholder="words.hint" />
          </label>
          <slot name="more" />
        </template>
        <label v-else class="field">{{ words.describe }}
          <textarea v-model="hint" rows="3" maxlength="500" :placeholder="words.example"></textarea>
        </label>
      </template>
      <template v-else>
        <slot :answer="answer" />
        <p class="hint">{{ words.done(answer.model) }} {{ answer.note }} {{ words.check }}</p>
      </template>
    </div>

    <template v-if="!answer">
      <div v-if="running" class="actions" role="status">
        <p>{{ words.busy }}</p>
        <button type="button" class="quiet" @click="running.abort()">{{ t.ask.stop }}</button>
      </div>
      <button v-else type="button" class="primary" :disabled="!ready" @click="ask">{{ words.action }}</button>
      <p class="hint">{{ words.who(model) }} {{ t.ask.confirm }}</p>
    </template>
    <button v-else type="button" class="quiet" @click="restart">{{ words.again }}</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
  </section>
</template>
