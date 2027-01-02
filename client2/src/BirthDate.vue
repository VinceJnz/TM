<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { collection } from './api'
import { ageGroupOn, dateAt, type AgeBand } from './domain'

const props = defineProps<{ required?: boolean; showGroup?: boolean }>()
const day = defineModel<string>({ required: true })
const first = '1900-01-01'
const today = dateAt(new Date().toISOString(), 'Pacific/Auckland')
const problem = computed(() => {
  if (!day.value) return ''
  if (day.value < first) return 'Enter a date on or after 1 January 1900.'
  if (day.value.length > 10 || day.value > today) return 'Date of birth cannot be in the future.'
  return ''
})
const display = computed(() => !!props.showGroup && !!day.value && !problem.value)
const { data, error, refetch } = useQuery({
  queryKey: ['age-bands'],
  enabled: display,
  queryFn: ({signal}) => collection<AgeBand>('/userAgeGroups', signal, 'offset'),
  staleTime: 0, gcTime: 0, retry: false,
})
const hint = computed(() => {
  if (!display.value || !data.value) return ''
  const group = ageGroupOn(day.value, today, data.value)
  return group ? 'Age group today · ' + group : 'No age range covers this date. You can still save.'
})
</script>
<template>
  <div>
    <v-text-field v-model="day" label="Date of birth" type="date" :required="required"
      :min="first" :max="today" :error-messages="problem" :hint="hint" persistent-hint />
    <div v-if="display && error" role="status">
      Age group unavailable. You can still save.
      <v-btn variant="text" size="small" @click="refetch()">Retry age group</v-btn>
    </div>
  </div>
</template>
