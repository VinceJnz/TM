<script setup lang="ts">
import { ref } from 'vue'
import { useSession } from './session'
import { useTripAdmin } from './useTripAdmin'
import { downloadCSV, importCSV, maxBytes, type Candidate } from './tripPlanning'
import LoadState from './LoadState.vue'
import TripBatch from './TripBatch.vue'

const session = useSession()
const dirty = ref(false)
const { choices, saving, signal } = useTripAdmin(dirty)
const { data, error, isPending, refetch } = choices
const rows = ref<Candidate[]>([])
const problem = ref('')
async function read(event:Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  problem.value = ''
  saving.value = true
  try {
    if (file.size>maxBytes) throw Error('Choose a file up to 1 MiB.')
    rows.value = importCSV(new TextDecoder('utf-8',{fatal:true}).decode(await file.arrayBuffer()))
    dirty.value = true
  } catch(e) {
    problem.value = e instanceof TypeError ? 'Upload a UTF-8 CSV file.' : (e as Error).message
  } finally { saving.value = false; input.value = '' }
}
</script>
<template>
  <div class="stack">
    <div><v-btn prepend-icon="arrow_back" variant="text" :to="{path:'/admin/events',query:$route.query}">Manage trips</v-btn></div>
    <h1>Import trips</h1>
    <p v-if="!session.canManageTrips">You have read-only access to trips.</p>
    <TripBatch v-else-if="rows.length" :rows="rows" :choices="data" :signal="signal" @busy="saving = $event" @done="dirty = false" @back="rows = []; dirty = false" />
    <LoadState v-else :pending="isPending" :error="error" @retry="refetch()">
      <v-card class="pa-5 stack">
        <h2>Prepare your schedule</h2>
        <p>Use UTF-8 CSV, up to 100 trips and 1 MiB. Start with a template or an exported schedule. Keep the header and enter 1 in trip_format.</p>
        <p>Use local dates like 2027-06-05T08:00 with Pacific/Auckland or include an explicit offset. Enter publication in booking_opens_at to open when published. Leave the leader blank if a planning group is assigned. The response committee is required.</p>
        <p>Enter the cancellation penalty in basis points (2500 means 25%). Retention is in months. Leave capacity blank to use stock limits alone.</p>
        <details><summary>Trip type, committee and leader IDs</summary>
          <h3>Trip types</h3><p v-for="t in data?.trip_types" :key="t.id">#{{ t.id }} · {{ t.name }}</p>
          <h3>Groups</h3><p v-for="g in data?.committees" :key="g.id">#{{ g.id }} · {{ g.name }}</p>
          <h3>Leaders</h3><p v-for="l in data?.leaders" :key="l.id">#{{ l.id }} · {{ l.name }}</p>
        </details>
        <div><v-btn variant="tonal" prepend-icon="download" @click="downloadCSV([],'trip-template.csv')">Download template</v-btn></div>
        <label class="stack">Choose CSV to preview<input type="file" accept=".csv,text/csv" :disabled="saving" @change="read" /></label>
        <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
      </v-card>
    </LoadState>
  </div>
</template>
<style scoped>input { max-width:100% }</style>
