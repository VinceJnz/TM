<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { collection, request } from './api'
import { useSession } from './session'
import { useEditor } from './admin'
import { dateAt, dateRange } from './domain'
import { shiftDay, type Cycle } from './membership'
import LoadState from './LoadState.vue'

const session = useSession()
const cache = useQueryClient()
const path = '/tm2/membership-cycles'
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['membershipCycles', session.user?.user_id],
  queryFn: async ({signal}) => (await collection<Cycle>(path,signal)).sort((a,b) => b.starts_on.localeCompare(a.starts_on)),
})
const { busy, dirty, discard, error: problem, notice, run } = useEditor()
const start = ref('')
const last = ref('')
const adding = ref(false)
const today = dateAt(new Date().toISOString(), 'Pacific/Auckland')
const valid = computed(() => start.value.length === 10 && last.value.length === 10 &&
  start.value >= '0001-01-01' && last.value >= start.value && last.value < '9999-12-31')
const overlap = computed(() => valid.value && data.value?.some(c => start.value < c.ends_on && last.value >= c.starts_on))
const current = computed(() => data.value?.find(c => c.starts_on <= today && today < c.ends_on))
const nextStart = computed(() => current.value && !data.value?.some(c => c.starts_on === current.value!.ends_on)
  ? current.value.ends_on : '')
function addCycle() {
  start.value = nextStart.value
  adding.value = true
}
function close() {
  adding.value = dirty.value = false
  start.value = last.value = problem.value = ''
}
function create() {
  if (!valid.value || overlap.value || !confirm('Create the cycle for ' + dateRange(start.value,last.value) + '? These dates cannot be edited.')) return
  void run(async () => {
    await request(path, undefined, { starts_on: start.value, ends_on: shiftDay(last.value,1) })
    close()
    await Promise.all([refetch(), cache.invalidateQueries({ queryKey: ['membership'] })])
  }, 'Membership cycle created.')
}
</script>
<template>
  <section class="stack">
    <header class="actions"><h2>Membership cycles</h2><v-spacer />
      <v-btn v-if="session.can(Resources.tm2MembershipCycles,'POST') && !adding" color="primary" prepend-icon="add" @click="addCycle">Add cycle</v-btn>
    </header>
    <p>Joining fees are prorated by the days remaining in the current cycle. The next consecutive cycle is offered at full price.</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <v-card v-if="adding && session.can(Resources.tm2MembershipCycles,'POST')" class="pa-5">
        <form class="stack" @submit.prevent="create" @input="dirty = true">
          <p v-if="nextStart && start===nextStart">This period starts the day after the current one ends, enabling advance renewal. Choose its final day before saving.</p>
          <p>Include the first and last day of cover, using New Zealand dates. Saved dates are permanent.</p>
          <div class="schedule-grid">
            <v-text-field v-model="start" type="date" label="First day of cover" required :disabled="busy" />
            <v-text-field v-model="last" type="date" label="Last day of cover" required :min="start" :disabled="busy" />
          </div>
          <v-alert v-if="overlap || problem" type="error" variant="tonal">{{ overlap ? 'These dates overlap an existing cycle.' : problem }}</v-alert>
          <div class="actions">
            <v-btn type="submit" color="primary" :loading="busy" :disabled="!valid || overlap">Create cycle</v-btn>
            <v-btn variant="text" @click="discard() && close()">Cancel</v-btn>
          </div>
        </form>
      </v-card>
      <p v-if="notice" role="status">{{ notice }}</p>
      <v-card v-if="!data?.length" class="pa-5">No cycles yet. Set up a cycle covering today to make membership offers available.</v-card>
      <v-card v-for="row in data" :key="row.id" class="record">
        <v-icon color="primary">date_range</v-icon>
        <div class="record-body"><div class="eyebrow">Cycle #{{ row.id }}</div>
          <h3>{{ dateRange(row.starts_on,shiftDay(row.ends_on,-1)) }}</h3></div>
        <v-chip :color="row.starts_on <= today && today < row.ends_on ? 'primary' : undefined">
          {{ row.starts_on > today ? 'Upcoming' : today < row.ends_on ? 'Current' : 'Ended' }}
        </v-chip>
      </v-card>
    </LoadState>
  </section>
</template>
