<script setup lang="ts">
import { computed } from 'vue'
import { dateAt } from './domain'

defineProps<{ required?: boolean }>()
const day = defineModel<string>({ required: true })
const first = '1900-01-01'
const today = dateAt(new Date().toISOString(), 'Pacific/Auckland')
const problem = computed(() => {
  if (!day.value) return ''
  if (day.value < first) return 'Enter a date on or after 1 January 1900.'
  if (day.value.length > 10 || day.value > today) return 'Date of birth cannot be in the future.'
  return ''
})
</script>
<template>
  <v-text-field v-model="day" label="Date of birth" type="date" :required="required"
    :min="first" :max="today" :error-messages="problem" hide-details="auto" />
</template>
