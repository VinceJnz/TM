<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import type { Summary } from './membership'
import { collection, json, request } from './api'
import { dateLabel, dateAt, matchTrip, tripDates, type Trip } from './domain'
import { useSession } from './session'
import { downloadCSV, stateLabel } from './tripPlanning'
import type { AdminEvent } from './tripAdmin'
import TripCalendar from './TripCalendar.vue'
import TripAlert from './TripAlert.vue'
import History from './History.vue'
import LoadState from './LoadState.vue'
import EventBooking from './EventBooking.vue'

interface ListedTrip extends Trip {
  leader_user_id?: number | null
  capacity?: number | null
  advertised?: boolean
  needs_leader?: boolean
  interested?: boolean
  contact?: string
  location?: string
  trip_type?: string
  state?: string
  booking_opens_at?: string | null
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
  queryFn: async ({signal}) => {
    if (admin) return collection<ListedTrip>('/tm2/events/admin',signal)
    const [open,planned] = await Promise.all([
      collection<ListedTrip>('/tm2/events',signal), collection<ListedTrip>('/tm2/trip-notices',signal),
    ])
    return [...open,...planned.filter(p => !open.some(t => t.id === p.id)).map(t => ({...t,advertised:true}))]
  }, staleTime: 0,
})
const trip = computed(() => data.value?.find(t => t.id === details))
const volunteering = ref(false)
const volunteerError = ref('')
async function volunteer() {
  const t = trip.value
  if (!t || !t.needs_leader || volunteering.value || !session.canBook) return
  if (!confirm(t.interested ? 'Withdraw your offer to lead?' : 'Share your name with trip administrators as a volunteer leader?')) return
  volunteering.value = true
  volunteerError.value = ''
  try {
    await request('/tm2/trip-notices/' + t.id + '/volunteer',undefined,{interested:!t.interested})
    await refetch()
  } catch {
    volunteerError.value = 'Could not update your offer. Check your membership and refresh this page.'
  } finally {volunteering.value = false}
}
const serviceDay = computed(() => trip.value && dateAt(trip.value.starts_at,trip.value.time_zone))
const { data: membership } = useQuery({
  queryKey: computed(() => ['membership', session.user?.user_id, 'trip', serviceDay.value]),
  enabled: computed(() => !!serviceDay.value && !admin && session.membership), staleTime: 0,
  queryFn: ({signal}) => json<Summary>('/tm2/membership-summary?on=' + serviceDay.value,signal),
})
const search = computed(() => String(route.query.q || ''))
const calendar = computed(() => admin && route.query.view === 'calendar')
const today = dateAt(new Date().toISOString(),'Pacific/Auckland')
const month = computed(() => {
  const m = String(route.query.month || '')
  return /^[1-9]\d{3}-(0[1-9]|1[0-2])$/.test(m) ? m : calendar.value ? today.slice(0,7) : ''
})
const status = computed(() => String(route.query.status || 'All trips'))
const day = ref('')
const selected = ref<number[]>([])
const filtered = computed(() => (data.value || [])
  .filter(t => matchTrip({...t,description:[t.description,t.location,t.trip_type].join(' ')}, search.value, month.value))
  .filter(t => !admin || status.value === 'All trips' || (status.value === 'Needs leader'
    ? t.state === 'draft' && !t.leader_user_id : stateLabel(t) === status.value.toLowerCase()))
  .sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at)))
const results = computed(() => !calendar.value || !day.value ? filtered.value :
  filtered.value.filter(t => dateAt(t.starts_at,t.time_zone) <= day.value && day.value <= dateAt(t.ends_at,t.time_zone)))
watch([month,status,search,calendar],() => { day.value = '' })
watch(results,() => { selected.value = [] })
function exportTrips() {
  const rows = results.value.filter(t => !selected.value.length || selected.value.includes(t.id))
  downloadCSV(rows as AdminEvent[],'trip-schedule.csv')
}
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
  <TripAlert v-if="!admin && !details" />
  <div v-if="route.params.id" class="actions mb-4">
    <v-btn variant="text" prepend-icon="arrow_back" to="/trips">All trips</v-btn>
    <v-btn variant="outlined" prepend-icon="close" @click="close">Close</v-btn>
  </div>
  <template v-else>
    <header :class="admin ? 'mb-5' : 'hero'">
      <div class="eyebrow">{{ admin ? 'Administration' : 'Club programme' }}</div>
      <h1>{{ admin ? 'Manage trips' : 'Explore trips' }}</h1>
      <p>{{ admin ? 'Review trip dates, booking windows and publication status.' : 'Upcoming trips and opportunities to lead' }}</p>
      <div v-if="admin" class="actions justify-start mt-4">
        <template v-if="session.canManageTrips">
          <v-btn color="primary" prepend-icon="add" :to="{path:'/admin/events/new',query:route.query}">Create trip</v-btn>
          <v-btn variant="tonal" prepend-icon="date_range" :to="{path:'/admin/events/series',query:route.query}">Create series</v-btn>
          <v-btn variant="tonal" prepend-icon="tune" to="/admin/events/policy">Booking policy</v-btn>
          <v-btn variant="tonal" prepend-icon="upload_file" :to="{path:'/admin/events/import',query:route.query}">Import CSV</v-btn>
        </template>
        <v-btn variant="text" prepend-icon="download" :disabled="!results.length" @click="exportTrips">
          {{ selected.length ? 'Export selected (' + selected.length + ')' : 'Export CSV' }}
        </v-btn>
      </div>
    </header>
    <div class="filters">
      <v-text-field label="Search trips" prepend-inner-icon="search" clearable
        :model-value="search" @update:model-value="filter('q', $event)" />
      <v-text-field type="month" label="Month" clearable
        :model-value="month" @update:model-value="filter('month', $event)" />
    </div>
    <div v-if="admin" class="filters">
      <v-select label="Trip status" :items="['All trips','Needs leader','Draft','Advertised','Published','Completed','Cancelled']"
        :model-value="status" @update:model-value="filter('status',$event)" />
      <v-btn variant="tonal" :prepend-icon="calendar ? 'view_list' : 'calendar_month'" @click="filter('view',calendar ? null : 'calendar')">
        {{ calendar ? 'List view' : 'Calendar view' }}
      </v-btn>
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
              <template v-if="trip.location"><dt>Location</dt><dd>{{ trip.location }}</dd></template>
              <template v-if="trip.trip_type"><dt>Trip type</dt><dd>{{ trip.trip_type }}</dd></template>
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
            <div v-if="trip.advertised" class="stack mt-4">
              <h2>{{ trip.needs_leader ? 'Volunteer leader wanted' : 'Planned trip' }}</h2>
              <p>Bookings are not open yet. {{ trip.contact ? 'Organised by ' + trip.contact + '.' : '' }}</p>
              <p v-if="trip.interested" role="status">You have volunteered. The club will confirm the leader.</p>
              <p v-if="volunteerError" role="alert">{{ volunteerError }}</p>
              <div v-if="trip.needs_leader && session.canBook">
                <v-btn color="primary" :loading="volunteering" @click="volunteer">{{ trip.interested ? 'Withdraw offer' : 'Volunteer to lead' }}</v-btn>
              </div>
            </div>
            <v-btn v-else-if="session.canBook && !booking" color="primary" class="mt-5"
              prepend-icon="person_add" @click="booking = true">Make a booking</v-btn>
          </section>
        </v-card>
        <EventBooking v-if="!trip.advertised && booking && session.canBook" :id="trip.id" @cancel="booking = false" />
      </template>
    </template>
    <template v-else>
      <TripCalendar v-if="calendar" :trips="filtered" :month="month" :key="status + search"
        @month="filter('month',$event)" @day="day = $event; filter('page',null)" />
      <div class="actions mb-3">
        <strong role="status">{{ results.length }} {{ results.length === 1 ? 'trip' : 'trips' }}</strong>
        <v-btn variant="text" prepend-icon="refresh" @click="refetch()">Refresh</v-btn>
      </div>
      <v-card v-if="!results.length" class="pa-6">
        {{ month || search || status !== 'All trips' ? 'No matching trips. Try a different month or search.' : 'No trips to show at the moment.' }}
      </v-card>
      <div class="stack">
        <v-card v-for="item in results.slice((page-1)*12, page*12)" :key="item.id" class="record">
          <v-checkbox v-if="admin" v-model="selected" :value="item.id" hide-details density="compact"
            :aria-label="'Select ' + item.name + ' ' + tripDates(item) + ' for export'" />
          <div class="calendar" aria-hidden="true">
            <span>{{ new Date(item.starts_at).toLocaleString('en-NZ', { month: 'short', timeZone: item.time_zone }) }}</span>
            <b>{{ dateAt(item.starts_at, item.time_zone).slice(-2) }}</b>
          </div>
          <div class="record-body">
            <div v-if="!admin && item.advertised" class="eyebrow">{{ item.needs_leader ? 'Volunteer leader wanted' : 'Planned trip' }} · {{ item.contact }}</div>
            <h2>{{ item.name }}</h2>
            <p>{{ tripDates(item) }}</p>
            <p v-if="item.location">{{ [item.location,item.trip_type].filter(Boolean).join(' · ') }}</p>
            <p v-if="!admin" class="excerpt">{{ item.description }}</p>
            <details v-else-if="item.booking_closes_at" class="mt-2">
              <summary>Booking window</summary>
              {{ item.booking_opens_at ? localTime(item.booking_opens_at, item.time_zone) : 'On publication' }} – {{ localTime(item.booking_closes_at, item.time_zone) }}
              ({{ item.time_zone }})
              <p class="description">{{ item.description }}</p>
            </details>
          </div>
          <template v-if="admin">
            <v-chip v-if="item.state === 'draft' && !item.leader_user_id" color="warning">Needs leader</v-chip>
            <v-chip color="primary">{{ stateLabel(item) }}</v-chip>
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
