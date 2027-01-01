<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'

/** What an action in a long sheet led to: error stays until the next action, done goes by itself. */
const props = defineProps<{ error: string; done: string }>()
const shown = ref('')
const box = ref<HTMLElement>()
let timer = 0
/** What was pressed last in this sheet: the button an answer belongs to. Enter in a field presses its button too. */
let pressed: Element | null = null
const press = (event: Event) => (pressed = event.target as Element)
const sheet = () => box.value?.closest('dialog')

watch(
  () => props.done,
  (done) => {
    clearTimeout(timer)
    shown.value = done
    if (done) timer = window.setTimeout(() => (shown.value = ''), 4000)
  },
)
// An error is pinned to the lower edge, and that is where the button that led to it often stands. The sheet then
// moves by as much as the error covers of it, and not at all where it covers nothing of it.
watch(
  () => props.error,
  async (error) => {
    if (!error) return
    await nextTick()
    const over = box.value?.firstElementChild?.getBoundingClientRect()
    const under = pressed?.isConnected ? pressed.getBoundingClientRect() : undefined
    if (over && under && under.bottom > over.top && under.top < over.bottom) sheet()!.scrollTop += under.bottom - over.top + 8
  },
)
onMounted(() => sheet()?.addEventListener('click', press, true))
onUnmounted(() => {
  clearTimeout(timer)
  sheet()?.removeEventListener('click', press, true)
})
</script>

<!-- Pinned to the lower edge of the sheet, so that it is seen wherever the sheet stands. -->
<template>
  <div ref="box" class="said" aria-live="polite">
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-else-if="shown" role="status">{{ shown }}</p>
  </div>
</template>
