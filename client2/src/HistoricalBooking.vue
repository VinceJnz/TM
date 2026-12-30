<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { collection } from './api'
import { useSession } from './session'
import { dateLabel } from './domain'
import LoadState from './LoadState.vue'

interface Participant { id: number; booking_id: number; person_name: string }
interface Receipt {
  id: number
  booking_id?: number
  payment_id?: number
  amount: number
  payment_date?: string | null
  refund_date?: string | null
}

const props = defineProps<{ id: number; personal: boolean }>()
const session = useSession()
const payment = ref<number>()
const rosterAccess = computed(() => props.personal ? session.ownRoster : session.anyRoster)
const paymentsAccess = computed(() => session.historyAccess.some(s => s.resource === 'payments'))
const refundsAccess = computed(() => session.historyAccess.some(s => s.resource === 'refunds'))
const key = computed(() => ['originalBooking', session.user?.user_id, props.personal, props.id] as const)

// Only retain the fields used by the disclosure. Never cache raw legacy responses.
const people = useQuery({
  queryKey: computed(() => [...key.value, 'participants']),
  enabled: rosterAccess,
  queryFn: async ({ signal }) => {
    const rows = await collection<Participant>('/bookings/' + props.id + '/bookingPeople', signal)
    return rows.map(row => {
      if (row.booking_id !== props.id) throw Error('Unexpected booking')
      return { id: row.id, name: row.person_name }
    })
  },
})

async function receipts(parent: number, refund: boolean, signal: AbortSignal) {
  const path = refund ? '/refunds/payment/' : '/payments/booking/'
  const rows = await collection<Receipt>(path + parent, signal)
  return rows.map(row => {
    if ((refund ? row.payment_id : row.booking_id) !== parent) throw Error('Unexpected receipt')
    const date = refund ? row.refund_date : row.payment_date
    return { id: row.id, amount: row.amount.toFixed(2), date: date ? dateLabel(date.slice(0, 10)) : 'Date unavailable' }
  })
}
const payments = useQuery({
  queryKey: computed(() => [...key.value, 'payments']),
  enabled: paymentsAccess,
  queryFn: ({ signal }) => receipts(props.id, false, signal),
})
const refunds = useQuery({
  queryKey: computed(() => [...key.value, 'refunds', payment.value] as const),
  enabled: computed(() => paymentsAccess.value && refundsAccess.value && !!payment.value),
  queryFn: ({ signal, queryKey }) => receipts(queryKey[5]!, true, signal),
})
</script>

<template>
  <div v-if="rosterAccess">
    <h4>Participants</h4>
    <LoadState :pending="people.isPending.value" :error="people.error.value" @retry="people.refetch()">
      <p v-if="!people.data.value?.length">No participants recorded.</p>
      <p v-for="person in people.data.value" :key="person.id">{{ person.name || 'Participant #' + person.id }}</p>
    </LoadState>
  </div>
  <div v-if="paymentsAccess">
    <h4>Payments</h4>
    <LoadState :pending="payments.isPending.value" :error="payments.error.value" @retry="payments.refetch()">
      <p v-if="!payments.data.value?.length">No payments recorded.</p>
      <div v-for="item in payments.data.value" :key="item.id" class="my-2">
        <div class="actions">
          <p>Payment #{{ item.id }} · {{ item.date }} · {{ item.amount }}</p>
          <v-btn v-if="refundsAccess" variant="text" :aria-expanded="payment === item.id"
            @click="payment = payment === item.id ? undefined : item.id">
            {{ payment === item.id ? 'Hide refunds' : 'View refunds' }}
          </v-btn>
        </div>
        <LoadState v-if="refundsAccess && payment === item.id" :pending="refunds.isPending.value"
          :error="refunds.error.value" @retry="refunds.refetch()">
          <p v-if="!refunds.data.value?.length">No refunds recorded.</p>
          <p v-for="refund in refunds.data.value" :key="refund.id">
            Refund #{{ refund.id }} · {{ refund.date }} · {{ refund.amount }}
          </p>
        </LoadState>
      </div>
    </LoadState>
  </div>
</template>
