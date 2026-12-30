<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { request } from './api'
import { dateLabel, dateRange } from './domain'
import { useSession } from './session'
import HistoricalBooking from './HistoricalBooking.vue'
import LoadState from './LoadState.vue'

interface RecordSummary {
  id: number
  trip_name: string
  from_date: string
  to_date: string
  trip_id?: number
  trip_from_date?: string
  trip_to_date?: string
  participants?: number | null
  currency?: string | null
  booking_price?: string | number | null
  difficulty_level?: string
  description?: string
  trip_status?: string
  booking_status?: string
  location?: string
  has_payment_history?: boolean
}

interface Transaction {
  id: number
  amount: number
  payment_id?: number
  booking_id?: number
  payment_date?: string | null
  refund_date?: string | null
}

function transactionSummary(row: Transaction, refund: boolean) {
  const date = refund ? row.refund_date : row.payment_date
  return {
    id: row.id, icon: 'receipt_long',
    name: (refund ? 'Refund #' : 'Payment #') + row.id,
    reference: refund ? 'Payment #' + row.payment_id : 'Booking #' + row.booking_id,
    dates: date ? dateLabel(date.slice(0, 10)) : 'Date unavailable',
    status: 'Amount ' + row.amount.toFixed(2),
    payment: false, location: '', details: null,
  }
}

function details(row: RecordSummary) {
  const start = row.from_date?.slice(0, 10)
  const end = row.to_date?.slice(0, 10)
  const outsideTrip = (row.trip_from_date && start < row.trip_from_date.slice(0, 10)) ||
    (row.trip_to_date && end > row.trip_to_date.slice(0, 10))
  return {
    trip: row.trip_id, participants: row.participants,
    price: row.booking_price, currency: row.currency?.trim(),
    description: row.description, difficulty: row.difficulty_level,
    dateWarning: !start || !end || row.to_date <= row.from_date
      ? 'Check the original booking dates.' : outsideTrip ? 'Booking dates fall outside the original trip.' : '',
  }
}

const props = defineProps<{ embedded?: 'myBookings' | 'trips' }>()
const session = useSession()
const expanded = ref<number>()
const selected = ref(props.embedded ?? session.historyAccess[0]?.resource)
const source = computed(() => session.historyAccess.find(item => item.resource === selected.value)
  ?? (props.embedded ? undefined : session.historyAccess[0]))
const cursors = ref([0])
const after = computed(() => cursors.value.at(-1) ?? 0)
watch(() => source.value?.resource, () => { cursors.value = [0] })

watch([source, after], () => { expanded.value = undefined })

const { data, isPending, error, refetch } = useQuery({
  queryKey: computed(() => ['history', session.user?.user_id, source.value?.resource, after.value] as const),
  enabled: computed(() => !!source.value),
  queryFn: async ({ signal, queryKey: [, , resource, cursor] }) => {
    const response = await request('/' + resource + '?pagination=cursor&limit=25&after=' + cursor, signal)
    const records: RecordSummary[] | Transaction[] = (await response.json()) ?? []
    const next = Number(response.headers.get('X-Next-Cursor'))
    if (!Array.isArray(records) || !Number.isSafeInteger(next) || (next !== 0 && next <= cursor)) {
      throw Error('Invalid history page')
    }
    // Cache only fields displayed here. Legacy responses include other account data.
    if (resource === 'payments' || resource === 'refunds') {
      return { rows: (records as Transaction[]).map(row => transactionSummary(row, resource === 'refunds')), next }
    }
    const rows = (records as RecordSummary[]).map(row => ({
      id: row.id, name: row.trip_name, icon: resource === 'trips' ? 'landscape' : 'event_available',
      reference: (resource === 'trips' ? 'Trip #' : 'Booking #') + row.id,
      dates: row.from_date && row.to_date ? dateRange(row.from_date.slice(0, 10), row.to_date.slice(0, 10)) : 'Dates unavailable',
      details: details(row),
      status: resource === 'trips' ? row.trip_status : row.booking_status,
      location: row.location, payment: row.has_payment_history,
    }))
    return { rows, next }
  },
})
</script>

<template>
  <div class="stack">
    <header v-if="embedded">
      <h2>{{ embedded === 'trips' ? 'Original trips' : 'Original bookings' }}</h2>
      <p>Read-only history from the original Trip Manager.{{ embedded === 'trips' ? ' Trip filters apply to the list above.' : '' }}</p>
    </header>
    <header v-else>
      <h1>Previous records</h1>
      <p class="mt-2">These records from the original Trip Manager are read-only. They keep their original reference numbers.</p>
    </header>
    <v-select v-if="!embedded && session.historyAccess.length > 1" v-model="selected" label="Show records"
      :items="session.historyAccess" item-title="label" item-value="resource" hide-details />
    <h2 v-else-if="!embedded">{{ source?.label }}</h2>
    <p v-if="source?.resource === 'payments' || source?.resource === 'refunds'">
      Amounts are shown as recorded. The original currency may be unknown.
    </p>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <p v-if="!data?.rows.length" role="status">No previous records to display.</p>
      <v-card v-for="row in data?.rows" :key="source?.resource + '-' + row.id" class="record">
        <v-icon color="primary" size="32">{{ row.icon }}</v-icon>
        <div class="record-body">
          <h3>{{ row.name }}</h3>
          <p>{{ row.dates }} <span v-if="row.location">· {{ row.location }}</span></p>
          <p>{{ row.reference }}
            <span v-if="row.payment"> · Payment history on file</span>
          </p>
        </div>
        <v-chip v-if="row.status" color="primary">{{ row.status }}</v-chip>
        <v-btn v-if="row.details" variant="tonal" color="primary" :aria-expanded="expanded === row.id"
          :aria-controls="'history-' + row.id" @click="expanded = expanded === row.id ? undefined : row.id">
          {{ expanded === row.id ? 'Hide details' : 'View details' }}
        </v-btn>
        <section v-if="row.details" v-show="expanded === row.id" :id="'history-' + row.id" class="w-100 stack">
          <v-divider />
          <template v-if="source?.resource === 'trips'">
            <p v-if="row.details.description" class="description">{{ row.details.description }}</p>
            <p v-if="row.details.difficulty">Grade · {{ row.details.difficulty }}</p>
            <p>Participants · {{ row.details.participants ?? 0 }}</p>
          </template>
          <template v-else-if="expanded === row.id">
            <p v-if="row.details.trip">Original trip #{{ row.details.trip }}</p>
            <p>
              <strong>{{ row.details.price == null ? 'Price not recorded' : 'Recorded price ' + row.details.price }}</strong>
              · {{ row.details.currency || 'Currency not recorded' }}
            </p>
            <v-alert v-if="row.details.dateWarning" type="warning" variant="tonal">{{ row.details.dateWarning }}</v-alert>
            <HistoricalBooking :id="row.id" :personal="source?.resource === 'myBookings'" />
          </template>
        </section>
      </v-card>
    </LoadState>
    <nav v-if="cursors.length > 1 || data?.next" class="actions" aria-label="Record pages">
      <v-btn variant="outlined" :disabled="cursors.length === 1" @click="cursors.pop()">Previous</v-btn>
      <span aria-live="polite">Page {{ cursors.length }}</span>
      <v-btn variant="outlined" :disabled="!data?.next" @click="data?.next && cursors.push(data.next)">Next</v-btn>
    </nav>
  </div>
</template>
