<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { collection } from './api'
import { dateRange, money } from './domain'
import { useSession } from './session'
import TripAlert from './TripAlert.vue'
import History from './History.vue'
import LoadState from './LoadState.vue'

interface Booking {
  id: number
  title: string
  event_id: number | null
  start_date: string
  end_date: string
  state: string
  amount_minor: number
  currency: string
}
const session = useSession()
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['bookings', session.user!.user_id],
  queryFn: ({ signal }) => collection<Booking>('/tm2/bookings', signal),
  select: rows => [...rows].sort((a, b) => b.start_date.localeCompare(a.start_date) || b.id - a.id),
  staleTime: 0,
})
</script>

<template>
  <header class="actions mb-5">
    <h1>My bookings</h1>
    <v-btn v-if="session.historyAccess.some(s => s.resource === 'myBookings')" to="/history" prepend-icon="history" variant="tonal">Previous records</v-btn>
    <v-btn prepend-icon="refresh" variant="text" @click="refetch()">Refresh</v-btn>
  </header>
  <TripAlert />
  <LoadState :pending="isPending" :error="error" @retry="refetch()">
    <v-card v-if="!data?.length" class="pa-6">
      <p class="mb-4">You have no new bookings.</p>
      <v-btn to="/trips" color="primary">Explore trips</v-btn>
    </v-card>
    <div class="stack">
      <v-card v-for="item in data" :key="item.id" class="record">
        <v-icon color="primary" size="32">{{ item.event_id ? 'landscape' : 'backpack' }}</v-icon>
        <div class="record-body">
          <div class="eyebrow">Booking #{{ item.id }}</div>
          <h2>{{ item.title }}</h2>
          <p>{{ dateRange(item.start_date, item.end_date) }}</p>
        </div>
        <strong>{{ money(item.amount_minor, item.currency) }}</strong>
        <v-chip color="primary">{{ item.state.replaceAll('_', ' ') }}</v-chip>
      </v-card>
    </div>
  </LoadState>
  <History v-if="session.historyAccess.some(s => s.resource === 'myBookings')" class="mt-6" embedded="myBookings" />
</template>
