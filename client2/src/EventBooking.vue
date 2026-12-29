<script setup lang="ts">
import { ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { json } from './api'
import type { EventForm } from './booking'
import LoadState from './LoadState.vue'
import DraftForm from './DraftForm.vue'
import Participant from './Participant.vue'

const props = defineProps<{ id: number }>()
defineEmits<{ cancel: [] }>()
const path = '/tm2/events/' + props.id
const { data, error, isPending, refetch } = useQuery({
  queryKey: ['event-form', props.id],
  queryFn: ({ signal }) => json<EventForm>(path + '/booking-form', signal),
  staleTime: Infinity, gcTime: 0,
})
const keys = ref([1])
const draft = ref<InstanceType<typeof DraftForm>>()
let sequence = 1
const editors = ref<InstanceType<typeof Participant>[]>([])
function build() {
  const people = editors.value.map(p => p.read())
  const ids = people.map(p => p.account_id).filter(Boolean)
  if (new Set(ids).size !== ids.length) throw Error('The same account cannot be added twice.')
  return { questionnaire_revision_id: data.value!.questionnaire_revision_id, people }
}
function remove(key: number) {
  if (window.confirm('Remove this participant and their answers?')) keys.value = keys.value.filter(k => k !== key)
}
</script>

<template>
  <LoadState :pending="isPending" :error="error" @retry="refetch()">
    <DraftForm v-if="data" ref="draft" :path="path + '/bookings'" :build="build">
      <div v-for="(key, i) in keys" :key="key" class="mb-4">
        <div class="actions mb-4">
          <h2>Participant {{ i + 1 }}</h2>
          <v-btn v-if="keys.length > 1" variant="text" @click="remove(key)">Remove</v-btn>
        </div>
        <Participant ref="editors" :form="data" :first="key === 1" />
        <v-divider class="mt-5" />
      </div>
      <div class="actions">
        <v-btn variant="outlined" prepend-icon="add" @click="keys.push(++sequence)">Add person</v-btn>
        <v-btn variant="text" @click="draft?.mayLeave() && $emit('cancel')">Cancel</v-btn>
      </div>
    </DraftForm>
  </LoadState>
</template>
