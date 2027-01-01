<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { rememberFocus } from './focus'
import { t } from './i18n'

defineProps<{ title: string; done?: string }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
let giveFocusBack = () => {}
onMounted(() => {
  giveFocusBack = rememberFocus(document)
  dialog.value!.showModal()
})
onUnmounted(() => giveFocusBack())

/**
 * A click beside the sheet closes it, but only one that began and ended there. A browser also reports a click on the
 * dialog when the mouse was pressed inside the sheet and let go beside it, which is how marking text in a field ends.
 */
let beside = false
const pressed = (event: PointerEvent) => (beside = event.target === dialog.value)
const released = (event: PointerEvent) => (beside &&= event.target === dialog.value)
function clicked() {
  if (beside) emit('close')
  beside = false
}
</script>

<template>
  <dialog ref="dialog" class="sheet" :aria-label="title" @cancel.self.prevent="emit('close')" @pointerdown="pressed" @pointerup="released" @click.self="clicked">
    <div>
      <header>
        <h2>{{ title }}</h2>
        <button type="button" class="quiet" @click="emit('close')">{{ done ?? t.common.cancel }}</button>
      </header>
      <slot />
    </div>
  </dialog>
</template>
