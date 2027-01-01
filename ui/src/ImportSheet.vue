<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { api, type Imported } from './api'
import { dayFull } from './format'
import { t } from './i18n'
import Sheet from './Sheet.vue'
import { importLines, somethingNew } from './transfer'

/**
 * Reads an export in: choose the file, see what it holds for this diary, then confirm. Nothing is written before
 * that. The card opens with the tap on its button and asks for the file itself; opened only after a file was chosen,
 * it would come too late for the browser to tell it apart from the sheet below when closing.
 */
const props = defineProps<{ user: string }>()
const emit = defineEmits<{ close: []; done: [result: Imported] }>()

const chosen = shallowRef<{ file: Blob; found: Imported } | null>(null)
const busy = ref(false)
const error = ref('')
const lines = computed(() => (chosen.value ? importLines(chosen.value.found) : []))
const brings = computed(() => !!chosen.value && somethingNew(chosen.value.found))
/** Where the file comes from, and a word of caution where that is not this account. */
const origin = computed(() => {
  const found = chosen.value?.found
  if (!found) return ''
  return [t.transfer.from(found.from, dayFull(found.exported.slice(0, 10))), found.from === props.user ? '' : t.transfer.other].filter(Boolean).join(' ')
})

async function attempt(action: () => Promise<void>) {
  busy.value = true
  error.value = ''
  try {
    await action()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function choose(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = '' // choosing the same file again must fire another event
  if (!file) return
  chosen.value = null
  attempt(async () => {
    chosen.value = { file, found: await api.importData(file, true) }
  })
}

const read = () => attempt(async () => emit('done', await api.importData(chosen.value!.file, false)))
</script>

<template>
  <Sheet :title="t.transfer.title" @close="emit('close')">
    <form novalidate @submit.prevent="read">
      <div class="card stack">
        <template v-if="chosen">
          <p>{{ origin }}</p>
          <dl v-if="lines.length" class="tallies">
            <template v-for="line in lines" :key="line.kind"><dt>{{ line.kind }}</dt><dd>{{ line.tally }}</dd></template>
          </dl>
        </template>
        <p class="hint">{{ chosen && !brings ? t.transfer.nothing : t.transfer.rule }}</p>
        <label class="quiet file" :class="{ off: busy }">{{ chosen ? t.transfer.another : t.transfer.choose }}<input type="file" accept="application/json,.json" :disabled="busy" @change="choose" /></label>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div v-if="brings" class="actions">
        <button class="primary" :disabled="busy">{{ busy ? t.transfer.busy : t.transfer.submit }}</button>
      </div>
    </form>
  </Sheet>
</template>
