<script setup lang="ts">
import { t } from './i18n'

export type Kind = 'food' | 'workout' | 'body'
defineProps<{ kind: Kind }>()
defineEmits<{ pick: [kind: Kind] }>()
const kinds: Kind[] = ['food', 'workout', 'body']
/** The colour of the area, as everywhere else. */
const area = { food: 'food', workout: 'train', body: 'body' }
</script>

<!-- What a new entry is about. Each kind has a sheet of its own; choosing another one opens that sheet instead. -->
<template>
  <div class="seg what" role="group" :aria-label="t.entry.what">
    <button v-for="other in kinds" :key="other" type="button" :class="area[other]" :aria-pressed="other === kind" @click="other !== kind && $emit('pick', other)">
      {{ t.common[other] }}
    </button>
  </div>
</template>
