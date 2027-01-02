<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { useSession } from './session'
import { collection, request } from './api'
import { useEditor } from './admin'
import { dateAt, dateLabel } from './domain'
import LoadState from './LoadState.vue'

interface Leading {
  id:number; name:string; starts_at:string; time_zone:string; version:number; details:string
}
interface Change extends Leading {
  event_id:number; sent_at:string; leader:boolean; recipient:boolean
  response:string|null; awaiting:number; withdrawals:{id:number;name:string}[]
}
const path = '/tm2/trip-updates'
const session = useSession()
const cache = useQueryClient()
const { data, isPending, refetch, error, isFetching } = useQuery({
  queryKey:['trip-updates',session.user?.user_id], staleTime:0,
  queryFn:async ({signal}) => {
    const [leading,updates] = await Promise.all([
      collection<Leading>(path + '/leading',signal),collection<Change>(path,signal),
    ])
    return {leading,updates:updates.reverse()}
  },
})
const { run, busy, error:problem, notice, discard, dirty } = useEditor()
const editing = ref<Leading>()
const details = ref('')
const locked = computed(() => busy.value || isFetching.value || !session.canBook)
function edit(t?:Leading) {
  if (!discard()) return
  dirty.value = false
  editing.value = t
  details.value = t?.details ?? ''
  notice.value = problem.value = ''
}
function reload() {
  if (!discard()) return
  editing.value = undefined
  dirty.value = false
  notice.value = problem.value = ''
  void refetch()
}
const confirmations = {
  notify:'Replace the trip description and send an in-app notice to booking owners and linked participants now?',
  accept:'Confirm you accept the change?',
  withdraw:'Ask the leader to arrange your withdrawal? Your name will be shared for follow-up. Your booking and payment remain in place.',
}
function act(row:Leading|Change, action:keyof typeof confirmations) {
  if (locked.value || !confirm(confirmations[action])) return
  const body = { version:row.version, action, ...('event_id' in row ? {update_id:row.id} : {details:details.value.trim()}) }
  void run(async () => {
    await request(path + '/' + ('event_id' in row ? row.event_id : row.id),undefined,body)
    editing.value = undefined
    dirty.value = false
    await Promise.all(['trips','trip-updates','inbox'].map(key => cache.invalidateQueries({queryKey:[key]})))
  },action === 'withdraw' ? 'Withdrawal requested. Your booking remains in place until the club confirms.' : 'Trip update recorded.')
}
</script>
<template>
  <section class="stack">
    <header class="actions"><h1>Trip updates</h1><v-btn variant="text" prepend-icon="refresh" :disabled="busy" @click="reload">Reload updates</v-btn></header>
    <p>Review changes to trips you have booked or help organise. If you booked for guests, share changes with them.</p>
    <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
    <p v-if="notice" role="status">{{ notice }}</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <h2 v-if="data?.leading.length">Trips you lead</h2>
      <v-card v-for="t in data?.leading" :key="'trip'+t.id" class="pa-5 stack">
        <div class="actions"><div class="record-body"><h3>{{ t.name }}</h3>{{ dateLabel(dateAt(t.starts_at,t.time_zone)) }}</div>
          <v-btn v-if="session.canBook && !editing"
            variant="tonal" color="primary" :disabled="locked" @click="edit(t)">Change details</v-btn>
        </div>
        <form v-if="editing?.id===t.id" class="stack" @submit.prevent="act(editing,'notify')">
          <p>Explain operational changes such as a new meeting point. Sending replaces the trip description and immediately notifies the group in Trip updates. Dates, prices and reservations stay fixed.</p>
          <v-textarea v-model="details" label="Revised trip description" variant="outlined" maxlength="4000" required
            :disabled="locked" autofocus @update:model-value="dirty = true" />
          <div class="actions">
            <v-btn type="submit" color="primary" :disabled="locked || !details.trim() || details.trim()===t.details">Notify participants</v-btn>
            <v-btn variant="text" @click="edit()">Cancel</v-btn>
          </div>
        </form>
      </v-card>
      <h2 v-if="data?.updates.length">Changes and replies</h2>
      <v-card v-else class="pa-5">No changes to review.</v-card>
      <v-card v-for="row in data?.updates" :key="row.id" class="pa-5 stack">
        <div><div class="eyebrow">{{ dateLabel(dateAt(row.sent_at,row.time_zone)) }} · Update #{{ row.id }}</div>
          <h3>{{ row.name }} · {{ dateLabel(dateAt(row.starts_at,row.time_zone)) }}</h3></div>
        <p class="description">{{ row.details }}</p>

          <p v-if="row.response">{{ row.response==='accept' ? 'You accepted this change.' : 'Withdrawal requested. Your booking remains in place until confirmed.' }}</p>
          <div v-else-if="row.recipient && session.canBook" class="actions justify-start">
            <v-btn color="primary" :disabled="locked || !!editing" @click="act(row,'accept')">Accept change</v-btn>
            <v-btn variant="tonal" :disabled="locked || !!editing" @click="act(row,'withdraw')">Request withdrawal</v-btn>
          </div>
          <template v-if="row.leader">
            <p>Awaiting {{ row.awaiting }} replies</p>
            <p v-for="person in row.withdrawals" :key="person.id">Follow up on withdrawal · {{ person.name }} (#{{ person.id }})</p>
          </template>
      </v-card>
    </LoadState>
  </section>
</template>
