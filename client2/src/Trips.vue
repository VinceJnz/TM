<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import type { Summary } from './membership'
import { collection, json } from './api'
import { dateLabel, dateAt, matchTrip, tripDates, type Trip } from './domain'
import { useSession } from './session'
import History from './History.vue'
import LoadState from './LoadState.vue'
import EventBooking from './EventBooking.vue'

interface ListedTrip extends Trip {
  state?: string
  booking_opens_at?: string
  booking_closes_at?: string
}

const route = useRoute()
const router = useRouter()
const session = useSession()
const admin = route.meta.access === 'admin'
const details = Number(route.params.id)
const booking = ref(false)
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['trips', session.user!.user_id, admin],
  queryFn: ({ signal }) => collection<ListedTrip>(admin ? '/tm2/events/admin' : '/tm2/events', signal),
})
const trip = computed(() => data.value?.find(t => t.id === details))
const serviceDay = computed(() => trip.value && dateAt(trip.value.starts_at,trip.value.time_zone))
const { data: membership } = useQuery({
  queryKey: computed(() => ['membership', session.user?.user_id, 'trip', serviceDay.value]),
  enabled: computed(() => !!serviceDay.value && !admin && session.membership), staleTime: 0,
  queryFn: ({signal}) => json<Summary>('/tm2/membership-summary?on=' + serviceDay.value,signal),
})
const search = computed(() => String(route.query.q || ''))
const month = computed(() => String(route.query.month || ''))
const results = computed(() => (data.value || [])
  .filter(t => matchTrip(t, search.value, month.value))
  .sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at)))
const pages = computed(() => Math.ceil(results.value.length / 12))
const page = computed(() => Math.min(pages.value || 1, Math.max(1, Math.floor(Number(route.query.page)) || 1)))
function filter(key: string, value: string | null) {
  router.replace({ query: { ...route.query, page: undefined, [key]: value || undefined } })
}
function localTime(instant: string, timeZone: string) {
  return new Intl.DateTimeFormat('en-NZ', { timeZone, dateStyle: 'medium', timeStyle: 'short' }).format(new Date(instant))
}
function close() {
  window.close()
  setTimeout(() => router.replace('/trips'), 200)
}
</script>

<template>
  <div v-if="route.params.id" class="actions mb-4">
    <v-btn variant="text" prepend-icon="arrow_back" to="/trips">All trips</v-btn>
    <v-btn variant="outlined" prepend-icon="close" @click="close">Close</v-btn>
  </div>
  <template v-else>
    <header :class="admin ? 'mb-5' : 'hero'">
      <div class="eyebrow">{{ admin ? 'Administration' : 'Club programme' }}</div>
      <h1>{{ admin ? 'Manage trips' : 'Explore trips' }}</h1>
      <p>{{ admin ? 'Review trip dates, booking windows and publication status.' : 'Upcoming trips open for booking' }}</p>
      <v-btn v-if="admin && session.canManageTrips" class="mt-4" color="primary" prepend-icon="add"
        :to="{ path: '/admin/events/new', query: route.query }">Create trip</v-btn>
    </header>
    <div class="filters">
      <v-text-field label="Search trips" prepend-inner-icon="search" clearable
        :model-value="search" @update:model-value="filter('q', $event)" />
      <v-text-field type="month" label="Month" clearable
        :model-value="month" @update:model-value="filter('month', $event)" />
    </div>
  </template>
  <LoadState :pending="isPending" :error="error" @retry="refetch()">
    <template v-if="route.params.id">
      <v-alert v-if="!trip" type="info" variant="tonal">This trip is no longer open for booking.</v-alert>
      <template v-else>
        <v-card class="mb-5">
          <div class="scenery" />
          <section class="pa-6">
            <div class="eyebrow">Trip details</div>
            <h1>{{ trip.name }}</h1>
            <p class="my-3 description">{{ trip.description }}</p>
            <dl>
              <dt>Start</dt><dd>{{ localTime(trip.starts_at, trip.time_zone) }}</dd>
              <dt>Finish</dt><dd>{{ localTime(trip.ends_at, trip.time_zone) }}</dd>
              <dt>Time zone</dt><dd>{{ trip.time_zone }}</dd>
            </dl>
            <p v-if="session.membership && membership && !membership.eligible" class="mt-4">
              <template v-if="membership.active && membership.covered_until && serviceDay && membership.covered_until < serviceDay">
                Your cover ends on {{ dateLabel(membership.covered_until) }}, before this trip starts.
              </template>
              Member prices require valid coverage on the trip start date.
              <router-link to="/membership">Check membership</router-link>
            </p>
            <v-btn v-if="session.canBook && !booking" color="primary" class="mt-5"
              prepend-icon="person_add" @click="booking = true">Make a booking</v-btn>
          </section>
        </v-card>
        <EventBooking v-if="booking && session.canBook" :id="trip.id" @cancel="booking = false" />
      </template>
    </template>
    <template v-else>
      <div class="actions mb-3">
        <strong role="status">{{ results.length }} {{ results.length === 1 ? 'trip' : 'trips' }}</strong>
        <v-btn variant="text" prepend-icon="refresh" @click="refetch()">Refresh</v-btn>
      </div>
      <v-card v-if="!results.length" class="pa-6">
        {{ month || search ? 'No matching trips. Try a different month or search.' : 'No trips to show at the moment.' }}
      </v-card>
      <div class="stack">
        <v-card v-for="item in results.slice((page-1)*12, page*12)" :key="item.id" class="record">
          <div class="calendar" aria-hidden="true">
            <span>{{ new Date(item.starts_at).toLocaleString('en-NZ', { month: 'short', timeZone: item.time_zone }) }}</span>
            <b>{{ dateAt(item.starts_at, item.time_zone).slice(-2) }}</b>
          </div>
          <div class="record-body">
            <h2>{{ item.name }}</h2>
            <p>{{ tripDates(item) }}</p>
            <p v-if="!admin" class="excerpt">{{ item.description }}</p>
            <details v-else-if="item.booking_opens_at && item.booking_closes_at" class="mt-2">
              <summary>Booking window</summary>
              {{ localTime(item.booking_opens_at, item.time_zone) }} – {{ localTime(item.booking_closes_at, item.time_zone) }}
              ({{ item.time_zone }})
              <p class="description">{{ item.description }}</p>
            </details>
          </div>
          <template v-if="admin">
            <v-chip color="primary">{{ item.state }}</v-chip>
            <v-btn color="primary" variant="tonal" :to="{ path: '/admin/events/' + item.id, query: route.query }">
              {{ session.canManageTrips && item.state === 'draft' ? 'Set up trip' : 'Review trip' }}
            </v-btn>
          </template>
          <v-btn v-else variant="tonal" color="primary" :to="'/trips/' + item.id" target="_blank" rel="noopener"
            :aria-label="'View ' + item.name + ' in a new tab'" append-icon="open_in_new">View trip</v-btn>
        </v-card>
      </div>
      <v-pagination v-if="pages > 1" class="mt-5" :length="pages" :model-value="page"
        @update:model-value="filter('page', String($event))" />
    </template>
  </LoadState>
  <History v-if="admin && !details && session.historyAccess.some(s => s.resource === 'trips')" class="mt-6" embedded="trips" />
</template>
