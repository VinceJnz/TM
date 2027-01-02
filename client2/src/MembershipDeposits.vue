<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref } from 'vue'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { collection, request } from './api'
import { useSession } from './session'
import { useEditor } from './admin'
import { dateAt, dateRange, dateLabel, money } from './domain'
import { cents, shiftDay, type Deposit } from './membership'
import LoadState from './LoadState.vue'

const props = defineProps<{ personal?: boolean }>()
const session = useSession()
const cache = useQueryClient()
const path = props.personal ? '/tm2/my-manual-membership-payments' : '/tm2/manual-membership-payments'
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['membership',session.user?.user_id,path], staleTime: 0,
  queryFn: async ({signal}) => (await collection<Deposit>(path,signal))
    .sort((a,b) => Number(!!a.received_on)-Number(!!b.received_on) || b.id-a.id),
})
const { dirty, discard, busy, error: problem, notice, run } = useEditor()
const today = dateAt(new Date().toISOString(),'Pacific/Auckland')
const editing = ref<number>()
const amount = ref('')
const date = ref('')
const reference = ref('')
const canRecord = computed(() => !props.personal && session.can(Resources.tm2ManualMembershipPayments,'POST'))
function edit(id?: number) {
  if (!discard()) return
  amount.value = date.value = reference.value = problem.value = notice.value = ''
  dirty.value = false
  editing.value = id
}
function save(row: Deposit) {
  if (!canRecord.value || row.received_on || editing.value !== row.id || cents(amount.value) !== row.amount_minor ||
    date.value < row.starts_on || date.value >= row.ends_on || date.value > today || !reference.value.trim()) return
  if (!confirm('Confirm receipt of ' + money(row.amount_minor,'NZD') + ' for ' + row.member_name + ' and activate the paid term?')) return
  void run(async () => {
    await request(path + '/' + row.id,undefined,{ amount_minor: row.amount_minor, received_on: date.value, deposit_reference: reference.value.trim() })
    editing.value = undefined
    dirty.value = false
    reference.value = ''
    await cache.invalidateQueries({queryKey:['membership']})
  },'Deposit recorded and membership term confirmed.')
}
</script>
<template>
  <section class="stack">
    <header class="actions"><h2>{{ personal ? 'Bank transfers' : 'Membership deposits' }}</h2>
      <v-spacer /><v-btn variant="text" prepend-icon="refresh" :disabled="dirty || busy" @click="refetch()">Refresh deposits</v-btn>
    </header>
    <p v-if="!personal">Match the payment reference, amount and received date against the bank statement. Only record money already received.</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <p v-if="!data?.length">No manual membership payments.</p>
      <v-card v-for="row in data" :key="row.id" class="pa-5 stack">
        <div class="actions">
          <div class="record-body">
            <div class="eyebrow">TM2-M-{{ row.id }}</div>
            <h3>{{ personal ? row.product_name : row.member_name }}</h3>
            <p>{{ dateRange(row.starts_on, shiftDay(row.ends_on,-1)) }}</p>
          </div>
          <strong>{{ money(row.amount_minor,'NZD') }}</strong>
          <v-chip color="primary">{{ row.received_on ? 'Received ' + dateLabel(row.received_on) : 'Awaiting deposit' }}</v-chip>
        </div>
        <p v-if="personal && !row.received_on">Contact the club to arrange the exact payment and quote TM2-M-{{ row.id }}.</p>
        <v-btn v-if="canRecord && !row.received_on && editing !== row.id" variant="tonal" :disabled="busy" @click="edit(row.id)">Record deposit</v-btn>
        <form v-if="canRecord && editing === row.id && !row.received_on" class="stack" @submit.prevent="save(row)" @input="dirty = true">
          <div class="schedule-grid">
            <v-text-field v-model="amount" label="Received amount (NZD)" inputmode="decimal" required :disabled="busy" />
            <v-text-field v-model="date" label="Received on" type="date" :min="row.starts_on" :max="today < row.ends_on ? today : shiftDay(row.ends_on,-1)" required :disabled="busy" />
            <v-text-field v-model="reference" label="Unique bank reference" required maxlength="200" :disabled="busy" />
          </div>
          <p v-if="amount && cents(amount) !== row.amount_minor" role="alert">The amount must match exactly.</p>
          <v-alert v-if="problem" type="error" variant="tonal">{{ problem }}</v-alert>
          <div class="actions">
            <v-btn type="submit" color="primary" :loading="busy" :disabled="cents(amount) !== row.amount_minor || !date || !reference.trim()">Confirm receipt</v-btn>
            <v-btn variant="text" @click="edit()">Cancel</v-btn>
          </div>
        </form>
      </v-card>
    </LoadState>
  </section>
</template>
