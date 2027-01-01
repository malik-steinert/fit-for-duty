<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'

/**
 * A field that says what is wrong with what stands in it, in the words of the app and before anything is sent: once the
 * person has left the field, and at once where `now` says that the form was tried. While the first attempt is being
 * typed it keeps quiet. The rule is a function that returns the reason or nothing, see account.ts.
 */
defineOptions({ inheritAttrs: false })
const props = defineProps<{ label: string; check: (typed: string) => string; now?: boolean }>()
const value = defineModel<string>({ required: true })
const left = ref(false)
const problem = computed(() => (left.value || props.now ? props.check(value.value) : ''))
watch(value, (typed) => typed === '' && (left.value = false)) // an emptied field starts over
const id = useId()
</script>

<template>
  <label class="field">
    {{ label }}
    <input v-model="value" v-bind="$attrs" :aria-invalid="problem ? 'true' : undefined" :aria-describedby="problem ? id : undefined" @blur="left = value !== ''" />
  </label>
  <p v-if="problem" :id="id" class="problem">{{ problem }}</p>
</template>
