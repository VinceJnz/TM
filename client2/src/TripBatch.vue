<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { json } from './api'
import { eventPath } from './tripAdmin'
import type { AdminChoices, Choice } from './tripAdmin'
import { useSession } from './session'
import { previewDates, type Candidate } from './tripPlanning'

const props = defineProps<{rows:Candidate[]; signal:AbortSignal; choices?:AdminChoices}>()
function label(options:Choice[]|undefined,id:number|null|undefined) {
  return id ? options?.find(item => item.id===id)?.name || '#' + id : 'unset'
}
const emit = defineEmits<{busy:[value:boolean];back:[];done:[]}>()
const session = useSession()
const cache = useQueryClient()
const messages:Record<string,string> = {
  invalid_event_time:'Check dates, time zone and daylight saving offsets.',
  invalid_event:'Check the name, contact, capacity and policy values.',
  assignment:'Check the committee, planning contact and time zone.',
  leader:'Leader needs active membership on this start date.',
  overlap:'Leader already assigned to an overlapping trip.',
  duplicate:'Duplicate name and start time.',
}
const waiting = ref(false)
const problem = ref('')
const checked = ref(false)
const finished = ref(false)
const result = ref<Record<number,{status:string;id?:number}>>({})
const selected = ref<number[]>([])
const ready = computed(() => props.rows.filter(r => result.value[r.row]?.status === 'ready'))
const created = computed(() => props.rows.filter(r => result.value[r.row]?.status === 'created').length)
async function submit(commit:boolean) {
  if (waiting.value || !session.canManageTrips) return
  const rows = props.rows.filter(r => !!r.draft && (!commit || selected.value.includes(r.row)))
  if (commit && (!rows.length || !confirm('Create ' + rows.length + ' independent trip drafts? No bookings or products will be copied.'))) return
  waiting.value = true
  emit('busy',true)
  problem.value = ''
  try {
    const results = rows.length ? await json<{status:string;id?:number}[]>(eventPath + '/batch',props.signal,
      {commit,rows:rows.map(r => r.draft)}) : []
    if (props.signal.aborted) return
    if (results.length !== rows.length) throw Error()
    rows.forEach((item,i) => {result.value[item.row] = results[i]})
    checked.value = true
    if (commit) {
      finished.value = true
      emit('done')
      await cache.invalidateQueries({queryKey:['trips']})
    } else selected.value = ready.value.map(r => r.row)
  } catch {
    checked.value = false
    problem.value = commit ? 'The result is uncertain. Preview again to check which trips were saved.' : 'Could not check these trips. Retry or review the input.'
  } finally {
    waiting.value = false
    emit('busy',false)
  }
}
onMounted(() => submit(false))
</script>
<template>
  <section class="stack">
    <h2>{{ finished ? 'Draft results' : 'Review proposed trips' }}</h2>
    <p v-if="waiting" role="status">Checking the schedule…</p>
    <v-alert v-if="problem" type="error" variant="tonal">{{ problem }} <v-btn @click="submit(false)">Retry preview</v-btn></v-alert>
    <template v-if="checked">
      <v-alert v-if="finished" :type="created ? 'success' : 'warning'" variant="tonal" role="status">{{ created }} created · {{ rows.length-created }} skipped</v-alert>
      <p v-else role="status">{{ selected.length }} selected · {{ rows.length-ready.length }} skipped due to conflicts or invalid data. Each selected trip will have its own leader, products and publication settings.</p>
      <v-card v-for="item in rows" :key="item.row" class="record">
        <v-checkbox v-if="!finished && result[item.row]?.status === 'ready'" v-model="selected" :value="item.row"
          :disabled="waiting" :aria-label="'Include row ' + item.row" hide-details density="compact" />
        <div class="record-body">
          <div class="eyebrow">Row {{ item.row }}</div>
          <h3>{{ item.name || 'Unnamed trip' }}</h3>
          <p>{{ item.draft && ['ready','created'].includes(result[item.row]?.status) ? previewDates(item.draft) : item.start }}</p>
          <p v-if="item.draft">{{ item.draft.location || 'Location unset' }} · {{ item.draft.trip_type_id ? label(choices?.trip_types,item.draft.trip_type_id) : 'Trip type unset' }}</p>
          <p v-if="item.draft">{{ item.draft.leader_user_id ? 'Leader · ' + label(choices?.leaders,item.draft.leader_user_id) : 'Seeking leader · ' + label(choices?.committees,item.draft.planning_group_id) }}
            · {{ item.draft.time_zone }}</p>
          <details v-if="item.draft"><summary>Review details</summary>
            <p>{{ item.draft.description }}</p>
            <p>Start {{ item.draft.starts_at }} · Finish {{ item.draft.ends_at }}</p>
            <p>Bookings {{ item.draft.booking_opens_at ?? 'on publication' }} to {{ item.draft.booking_closes_at }}</p>
            <p>Planning group {{ label(choices?.committees,item.draft.planning_group_id) }} · Response committee {{ label(choices?.committees,item.draft.committee_group_id) }}</p>
            <p>Limit {{ item.draft.capacity ?? 'by stock' }} · Penalty {{ item.draft.cancellation_penalty_bps / 100 }}% after {{ item.draft.cancellation_cutoff_at }} · Keep questionnaire answers for {{ item.draft.response_retention_months }} months after the trip</p>
          </details>
        </div>
        <v-btn v-if="result[item.row]?.id" variant="tonal" :to="'/admin/events/' + result[item.row].id">Open draft #{{ result[item.row].id }}</v-btn>
        <v-chip v-else-if="result[item.row]?.status === 'ready'">{{ finished ? 'Skipped' : 'Ready' }}</v-chip>
        <p v-else class="text-error">{{ item.error || messages[result[item.row]?.status] || 'Check the row.' }}</p>
      </v-card>
    </template>
    <div class="actions">
      <v-btn variant="text" :disabled="waiting" @click="emit('back')">{{ finished ? 'Start over' : 'Back to input' }}</v-btn>
      <v-btn v-if="checked && !finished" color="primary" :disabled="waiting || !selected.length" @click="submit(true)">Create selected drafts</v-btn>
      <v-btn v-if="finished" color="primary" to="/admin/events">View trips</v-btn>
    </div>
  </section>
</template>
