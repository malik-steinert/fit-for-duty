<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { t } from './i18n'
import { shrink } from './photo'

const max = 6 // the server refuses more
const photos = defineModel<Blob[]>({ required: true })
const emit = defineEmits<{ problem: [message: string] }>()
// The list of this component is the truth: the model only follows after the parent has rendered again.
const taken = ref<{ photo: Blob; address: string }[]>([])
const publish = () => (photos.value = taken.value.map((shot) => shot.photo))
/**
 * The camera was opened and no photo came back. A page cannot ask for the camera here: the button hands over to the
 * camera of the system inside the browser app, and where that app may not use it the picture just stays black.
 * So the way out is said instead.
 */
const noPhoto = ref(false)

async function pick(event: Event) {
  const input = event.target as HTMLInputElement
  const files = [...(input.files ?? [])]
  input.value = '' // choosing the same photo again must fire another event
  emit('problem', '')
  noPhoto.value = false
  for (const file of files) {
    if (taken.value.length >= max) return emit('problem', t.ask.tooMany(max))
    try {
      const photo = await shrink(file)
      taken.value.push({ photo, address: URL.createObjectURL(photo) })
      publish()
    } catch (e) {
      emit('problem', (e as Error).message)
    }
  }
}

function drop(index: number) {
  URL.revokeObjectURL(taken.value.splice(index, 1)[0].address)
  emit('problem', '')
  publish()
}

onUnmounted(() => taken.value.forEach((shot) => URL.revokeObjectURL(shot.address)))
</script>

<template>
  <div v-if="taken.length < max" class="pickers">
    <label class="pick">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 8h3l1.5-2h7L17 8h3v11H4z" /><circle cx="12" cy="13" r="3.5" /></svg>
      {{ taken.length ? t.ask.morePhotos : t.ask.takePhoto }}<input type="file" accept="image/*" capture="environment" @change="pick" @cancel="noPhoto = true" />
    </label>
    <label class="pick">
      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="5" width="16" height="14" rx="2" /><path d="M4 16l4.5-4.5 3.5 3.5 2.5-2.5L20 17" /><circle cx="15.5" cy="9.5" r="1.3" /></svg>
      {{ t.ask.gallery }}<input type="file" accept="image/*" multiple @change="pick" />
    </label>
  </div>
  <p v-if="noPhoto" class="hint" role="status">{{ t.ask.noPhoto(t.ask.gallery) }}</p>
  <ul v-if="taken.length" class="shots" :class="{ single: taken.length === 1 }" :aria-label="t.ask.chosen">
    <li v-for="(shot, i) in taken" :key="shot.address">
      <img :src="shot.address" :alt="t.ask.photo(i + 1)" />
      <button type="button" :aria-label="t.ask.dropPhoto(i + 1)" @click="drop(i)">×</button>
    </li>
  </ul>
</template>
