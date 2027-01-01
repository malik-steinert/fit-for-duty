<script setup lang="ts">
import { t } from './i18n'

export type Mode = 'photo' | 'text' | 'barcode' | 'manual'
/** modes are the ways this server offers, in the order they are shown. */
defineProps<{ mode: Mode; modes: Mode[] }>()
defineEmits<{ pick: [mode: Mode] }>()
const label = (mode: Mode) => ({ photo: t.entry.photo, text: t.entry.describe, barcode: t.entry.barcode, manual: t.entry.manual })[mode]
</script>

<!-- How a new entry is made: by photo, by describing it, from a barcode, or by hand. Tiles, so that it does not read as a second row of tabs. -->
<template>
  <div class="methods modes" :class="{ four: modes.length > 3 }" role="group" :aria-label="t.entry.modes">
    <button v-for="one in modes" :key="one" type="button" :aria-pressed="one === mode" @click="$emit('pick', one)">
      <svg v-if="one === 'photo'" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 8h3l1.5-2h7L17 8h3v11H4z" /><circle cx="12" cy="13" r="3.5" /></svg>
      <svg v-else-if="one === 'text'" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 7h14" /><path d="M5 12h14" /><path d="M5 17h9" /></svg>
      <svg v-else-if="one === 'barcode'" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6v12" /><path d="M7.5 6v12" /><path d="M10 6v9" /><path d="M13.5 6v9" /><path d="M16.5 6v12" /><path d="M20 6v12" /></svg>
      <svg v-else viewBox="0 0 24 24" aria-hidden="true"><path d="M5 19l1-4L16 5l3 3L9 18z" /><path d="M14 7l3 3" /></svg>
      {{ label(one) }}
    </button>
  </div>
</template>
