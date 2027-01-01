<script setup lang="ts">
import { computed } from 'vue'
import { curve } from './body'
import { dayShort, today, weekdayShort } from './format'
import { t } from './i18n'

/** One value per day, null where there is none, and where a day has a second, lower value a second line for it. least is the span the chart shows at least, so that small changes stay small. */
const props = defineProps<{ days: { day: string; value: number | null; lower?: number | null }[]; least: number; label: string; format: (value: number) => string }>()
const picked = defineModel<number>('picked', { required: true })

const size = 100
const line = computed(() => curve(props.days, size, props.least))
/** Label the ends and the middle; a week has room for every weekday. */
const ticks = computed(() =>
  props.days.length <= 8
    ? props.days.map((d) => (d.day === today() ? t.common.todayShort : weekdayShort(d.day)))
    : [0, Math.floor((props.days.length - 1) / 2), props.days.length - 1].map((i) => dayShort(props.days[i].day)),
)
const within = (index: number) => Math.min(props.days.length - 1, Math.max(0, index))
function pick(event: PointerEvent) {
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect()
  picked.value = within(Math.floor(((event.clientX - box.left) / box.width) * props.days.length))
}
</script>

<!-- A curve through the days that have a value, in the colour of the area it stands in, with its lines named at the right. -->
<template>
  <div class="chart" :class="{ dense: days.length > 31 }">
    <div class="plot" tabindex="0" role="group" :aria-label="label" @pointerdown="pick" @keydown.left.prevent="picked = within(picked - 1)" @keydown.right.prevent="picked = within(picked + 1)">
      <svg :viewBox="`0 0 ${days.length} ${size}`" preserveAspectRatio="none" aria-hidden="true">
        <line v-for="mark in line.lines" :key="mark.value" class="grid" x1="0" :x2="days.length" :y1="mark.y" :y2="mark.y" />
        <rect v-if="picked >= 0" class="picked" :x="picked" y="0" width="1" :height="size" />
        <polyline class="curve" :points="line.points.map((p) => `${p.x},${p.y}`).join(' ')" />
        <polyline v-if="line.under.length" class="curve under" :points="line.under.map((p) => `${p.x},${p.y}`).join(' ')" />
      </svg>
      <!-- The dots are laid over the drawing: inside it they would be stretched with it. -->
      <i v-for="p in line.points" :key="p.x" :style="{ left: `${(p.x / days.length) * 100}%`, top: `${(p.y / size) * 100}%` }"></i>
      <i v-for="p in line.under" :key="`under ${p.x}`" class="under" :style="{ left: `${(p.x / days.length) * 100}%`, top: `${(p.y / size) * 100}%` }"></i>
    </div>
    <span v-for="mark in line.lines" :key="mark.value" class="y" :style="{ top: `${(mark.y / size) * 100}%` }">{{ format(mark.value) }}</span>
  </div>
  <div class="ticks" :class="{ week: ticks.length > 3 }" aria-hidden="true"><span v-for="(tick, i) in ticks" :key="i">{{ tick }}</span></div>
</template>
