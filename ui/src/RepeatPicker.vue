<script setup lang="ts" generic="T">
import { ref, shallowRef, watch } from 'vue'
import { t } from './i18n'
import Sheet from './Sheet.vue'

/** Something that was logged before and can be taken over as a whole: how it is listed, and the thing itself. */
export interface Earlier<T> {
  id: number | string
  title: string
  detail: string
  item: T
}
/** search returns the usual ones for an empty query and looks through everything for any other. */
/** label stands on the button; heading names the card where the button shows what is chosen instead. */
const props = defineProps<{ label: string; heading?: string; search: (query: string) => Promise<Earlier<T>[]> }>()
/** pick hands over the thing itself: a list kept outside could be that of another search by then. */
const emit = defineEmits<{ pick: [item: T] }>()

const open = ref(false)
const query = ref('')
const found = shallowRef<Earlier<T>[] | null>(null)
/** Why the last search gave nothing to choose from. A search that failed is not a diary without entries. */
const failed = ref('')
let request = 0
let waiting: ReturnType<typeof setTimeout> | undefined

async function look() {
  const mine = ++request
  try {
    const list = await props.search(query.value.trim())
    if (mine === request) [found.value, failed.value] = [list, '']
  } catch (e) {
    if (mine === request) [found.value, failed.value] = [[], (e as Error).message]
  }
}
watch(open, (now) => {
  query.value = ''
  if (now) look()
})
watch(query, () => {
  clearTimeout(waiting)
  if (open.value) waiting = setTimeout(look, 200) // closing empties the field, which is nothing to look up
})

function pick(item: T) {
  open.value = false
  emit('pick', item)
}
</script>

<!-- A button in the sheet, and a card of its own on top of it: a search field and the few that search returns. -->
<template>
  <button type="button" class="choose" aria-haspopup="dialog" @click="open = true">{{ label }} <i aria-hidden="true">›</i></button>
  <Sheet v-if="open" :title="heading ?? label" @close="open = false">
    <div class="picking">
      <div class="field"><input v-model="query" type="search" enterkeyhint="search" autocomplete="off" :placeholder="t.common.search" :aria-label="t.common.search" /></div>
      <ul v-if="found?.length" class="again card" :aria-label="heading ?? label">
        <li v-for="one in found" :key="one.id">
          <button type="button" @click="pick(one.item)">
            <span>{{ one.title }} <small>{{ one.detail }}</small></span>
          </button>
        </li>
      </ul>
      <p v-else-if="failed" class="error" role="alert">{{ t.common.searchFailed(failed) }}</p>
      <p v-else-if="found" class="hint">{{ query.trim() ? t.common.notFound : t.common.nothingYet }}</p>
    </div>
  </Sheet>
</template>
