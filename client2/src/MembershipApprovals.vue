<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { collection, request } from './api'
import { dateAt, dateLabel, dateRange } from './domain'
import { useSession } from './session'
import { useEditor } from './admin'
import { shiftDay, type Application } from './membership'
import LoadState from './LoadState.vue'

const session = useSession()
const cache = useQueryClient()
const path = '/tm2/membership-approvals'
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['membership',session.user?.user_id,path], staleTime: 0,
  queryFn: ({signal}) => collection<Application>(path,signal),
})
const { run, busy, dirty, discard, error: problem, notice } = useEditor()
const editing = ref<Application>()
const reason = ref('')
const account = String(useRoute().query.account ?? '')
const search = ref(/^\d+$/.test(account) ? account : '')
const filter = ref(search.value ? 'All' : 'Pending')
const page = ref(1)
const matches = computed(() => (data.value ?? []).filter(row =>
  (filter.value === 'All' || row.status === filter.value.toLowerCase()) &&
  (/^\d+$/.test(search.value.trim()) ? row.user_id === Number(search.value.trim()) :
    row.name.toLowerCase().includes(search.value.trim().toLowerCase()))))
watch([search,filter,data],() => { page.value=1 })
function edit(row?: Application) {
  if (!discard()) return
  editing.value = row
  dirty.value = false
  reason.value = problem.value = notice.value = ''
}
function reload() {
  if (busy.value || (editing.value && !confirm('Reload applications and discard this review?'))) return
  editing.value = undefined
  dirty.value = false
  problem.value = notice.value = ''
  void refetch()
}
function decide(status: 'approved'|'declined') {
  const a = editing.value
  if (!a || a.user_id === session.user?.user_id || (status === 'declined' && !reason.value.trim())) return
  if (!confirm((status === 'approved' ? 'Approve ' : 'Decline ') + a.name + ' for cycle #' + a.cycle_id + '? This decision is final.')) return
  void run(async () => {
    await request(path + '/' + a.id,undefined,{status,version:a.version,reason:reason.value.trim()})
    dirty.value = false
    editing.value = undefined
    await cache.invalidateQueries({queryKey:['membership']})
  },status === 'approved' ? 'Application approved. The applicant can now pay or confirm a free term in My membership.' : 'Application declined.')
}
</script>
<template>
  <section class="stack">
    <header class="actions"><h2>Membership approvals</h2>
      <v-btn variant="text" prepend-icon="refresh" :disabled="busy" @click="reload">Reload applications</v-btn>
    </header>
    <p>Review each application before checkout. Approval allows purchase for that cycle. Only a confirmed term gives member prices.</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <div class="filters">
        <v-text-field v-model="search" label="Search by name or account ID" prepend-inner-icon="search" :disabled="!!editing" />
        <v-select v-model="filter" label="Decision" :items="['Pending','Approved','Declined','Expired','All']" :disabled="!!editing" />
      </div>
      <p v-if="notice" role="status">{{ notice }}</p>
      <v-card v-if="!matches.length" class="pa-5">
        <h3>{{ filter === 'Pending' && !search ? 'No applications awaiting review' : 'No matching applications' }}</h3>
        <p v-if="!data?.length || search">Ask the person to open My membership and apply or renew for the correct dates. <router-link to="/admin/memberships">Check membership setup</router-link></p>
      </v-card>
      <v-card v-for="row in matches.slice((page-1)*12,page*12)" :key="row.id" class="pa-5 stack">
        <div class="actions"><div class="record-body">
          <div class="eyebrow">{{ row.status }} · Cycle #{{ row.cycle_id }}</div>
          <h3>{{ row.name }} · #{{ row.user_id }}</h3>
          <p>{{ dateRange(row.starts_on,shiftDay(row.ends_on,-1)) }}</p>
          <p>Requested {{ dateLabel(dateAt(row.requested_at,'Pacific/Auckland')) }}
            <template v-if="row.decided_at"> · Reviewed {{ dateLabel(dateAt(row.decided_at,'Pacific/Auckland')) }} by #{{ row.reviewer }}</template>
          </p><p v-if="row.reason">{{ row.reason }}</p>
        </div>
        <template v-if="row.status === 'pending'">
          <p v-if="row.user_id === session.user?.user_id">Another reviewer must decide your application.</p>
          <v-btn v-else-if="session.can(Resources.tm2MembershipApprovals,'POST') && editing?.id !== row.id" color="primary" :disabled="busy" @click="edit(row)">Review</v-btn>
        </template></div>
        <div v-if="editing?.id === row.id && session.can(Resources.tm2MembershipApprovals,'POST')" class="stack">
          <v-textarea v-model="reason" autofocus variant="outlined" rows="2" maxlength="500" :disabled="busy"
            label="Message to applicant" hint="Required to decline. The applicant can read this message." persistent-hint @update:model-value="dirty = true" />
          <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
          <div class="actions">
            <v-btn color="primary" :disabled="busy" @click="decide('approved')">Approve</v-btn>
            <v-btn color="error" variant="tonal" :disabled="busy || !reason.trim()" @click="decide('declined')">Decline</v-btn>
            <v-btn variant="text" :disabled="busy" @click="edit()">Cancel</v-btn>
          </div>
        </div>
      </v-card>
      <v-pagination v-if="matches.length > 12" v-model="page" :length="Math.ceil(matches.length/12)" :disabled="!!editing" />
    </LoadState>
  </section>
</template>
