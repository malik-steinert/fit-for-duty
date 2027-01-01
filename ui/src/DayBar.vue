<script setup lang="ts">
import { computed } from 'vue'
import type { Entry } from './api'

const props = defineProps<{ entries: Entry[]; goal: number | null }>()

const total = computed(() => props.entries.reduce((sum, e) => sum + e.kcal, 0))
const full = computed(() => Math.max(props.goal ?? 0, total.value, 1))
</script>

<!-- One segment per entry, as wide as its share of the day. The mark shows the goal once it is passed. -->
<template>
  <div class="daybar" aria-hidden="true">
    <span v-for="entry in entries" :key="entry.id" :style="{ width: `${(entry.kcal / full) * 100}%` }"></span>
    <i v-if="goal && total > goal" :style="{ left: `${(goal / full) * 100}%` }"></i>
  </div>
</template>
