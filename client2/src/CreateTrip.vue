<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { ApiError, collection, json, request } from './api'
import { useSession } from './session'
import { dateLabel } from './domain'
import { shiftDay } from './membership'
import { bookingDefault, bookingKeys, bookingPolicy, departures, offsetFor, series, wallTime, type BookingKey, type Candidate, type Draft } from './tripPlanning'
import TripBatch from './TripBatch.vue'
import { type AdminEvent, type BookingPolicy, basisPoints, eventPath, occurrences, penaltyError, schedule, timeFields } from './tripAdmin'
import { useTripAdmin } from './useTripAdmin'
import LoadState from './LoadState.vue'

const session = useSession()
const router = useRouter()
const route = useRoute()
const cache = useQueryClient()
const dirty = ref(false)
const { choices, saving, signal } = useTripAdmin(dirty)
const { data } = choices
const source = Number(route.params.id)
const editing = route.meta.action === 'edit'
const multiple = route.meta.action === 'series'
const title = editing ? 'Edit trip' : multiple ? 'Create series' : source ? 'Duplicate trip' : 'Create trip'
const original = ref<AdminEvent>()
const events = useQuery({
  queryKey: ['trips',session.user?.user_id,true], enabled: !!source && session.canManageTrips, staleTime: 0,
  queryFn: ({signal}) => collection<AdminEvent>(eventPath,signal),
})
const isPending = computed(() => choices.isPending.value || (!!source && events.isFetching.value))
const error = computed(() => choices.error.value || (source ? events.error.value : null))
const interval = ref(1)
const periods = ['Weekly', 'Fortnightly', 'Monthly', 'Custom weeks', 'Custom months']
const period = ref('Weekly')
const count = ref(4)
const byDate = ref(false)
const until = ref('')
const customInterval = computed(() => period.value.startsWith('Custom'))
const monthly = computed(() => period.value === 'Monthly' || period.value === 'Custom months')
const repeat = computed(() => customInterval.value ? Number(interval.value) : period.value === 'Fortnightly' ? 2 : 1)
const limit = computed(() => byDate.value ? until.value : Number(count.value))
const summary = computed(() => {
  if (!times.starts_at) return 'Enter the first trip start to see departure dates.'
  try {
    const days = departures(times.starts_at.slice(0,10),repeat.value,limit.value,monthly.value)
    const describe = (day:string) => shiftDay(day,0) === day ? dateLabel(day) : day + ' (skipped)'
    const shown = days.length > 4 ? [...days.slice(0,2),'...',days[days.length-1]] : days
    return days.length + (days.length===1 ? ' trip' : ' trips') + ' · ' + shown.map(d => d==='...' ? d : describe(d)).join(' · ')
  } catch (e) { return (e as Error).message }
})
const preview = ref<Candidate[]>([])
const conflict = ref(false)
async function refetch() {
  if (dirty.value && !confirm('Discard your edits and reload this trip?')) return
  original.value = undefined
  conflict.value = uncertain.value = false
  problem.value = ''
  await Promise.all([choices.refetch(),source && events.refetch()])
}
const problem = ref('')
const uncertain = ref(false)
const form = reactive({
  name: '', description: '', location: '', trip_type_id:null as number|null, leader_user_id: null as number | null,
  committee_group_id: null as number | null, time_zone: 'Pacific/Auckland',
  planning_group_id: null as number | null, capacity: '' as string | number,
  response_retention_months: 6, penalty: '',
})
const times = reactive({ starts_at: '', ends_at: '', booking_opens_at: '', booking_closes_at: '', cancellation_cutoff_at: '' })
const offsets = reactive<Partial<typeof times>>({})
const zones = [...new Set(['Pacific/Auckland', 'UTC', ...Intl.supportedValuesOf('timeZone')])]
const fields = Object.keys(timeFields) as (keyof typeof times)[]
const tripFields = computed(() => (['starts_at','ends_at'] as const).map(key => ({
  key, label: timeFields[key], choices: occurrences(times[key], form.time_zone),
})))
const showDates = ref(false)
const policy = ref<BookingPolicy>()
const showPenalty = ref(false)
function usePolicyPenalty() {
  if (policy.value) form.penalty = String(policy.value.cancellation_penalty_bps / 100)
  showPenalty.value = false
}
const onPublish = ref(false)
const published = computed(() => editing && original.value?.state==='published')
const overrides = reactive<Partial<Record<BookingKey,boolean>>>({})
const bookingFields = computed(() => bookingKeys.map(key => ({
  key, label: timeFields[key], choices: occurrences(times[key], form.time_zone),
})))
const bookingClosed = computed(() => (occurrences(times.booking_closes_at,form.time_zone).at(-1)?.instant ?? Infinity) <= Date.now())
function localLabel(value: string) {
  return dateLabel(value.slice(0,10)) + ' · ' + value.slice(11,16)
}
function rule(key: BookingKey) {
  if (key === 'booking_opens_at' && onPublish.value) return 'On publication'
  if (overrides[key]) return editing ? 'Saved or adjusted date' : 'Custom date'
  const days = policy.value?.[bookingPolicy[key]]
  if (!days) return 'At departure'
  return days + (days === 1 ? ' day' : ' days') + ' before departure'
}
function overrideDate(key: BookingKey, value: string) {
  overrides[key] = true
  delete offsets[key]
  times[key] = value
}
function applyPolicy(start:string) {
  if (!policy.value) return
  for (const key of bookingKeys) {
    if (overrides[key]) continue
    const days = policy.value[bookingPolicy[key]]
    if (key==='booking_opens_at') onPublish.value = days===null
    times[key] = bookingDefault(start,days)
    delete offsets[key]
  }
}
function resetDates() {
  for (const key of bookingKeys) overrides[key] = key==='booking_opens_at' && !!published.value
  applyPolicy(times.starts_at)
}
watch(() => times.starts_at, applyPolicy, {flush:'sync'})
watch([form,times,offsets,interval,period,until,count,byDate,onPublish], () => { dirty.value = true },{flush:'sync'})
watch(() => form.time_zone, () => {
  for (const key of fields) delete offsets[key]
},{flush:'sync'})
watch([data,choices.isFetching], ([choicesData,loading]) => {
  if (loading || !choicesData?.booking_policy || policy.value) return
  policy.value = {...choicesData.booking_policy}
  if (!editing) {
    resetDates()
    usePolicyPenalty()
  }
  dirty.value = false
}, {immediate:true})
watch([events.data,events.isFetching],([rows,fetching]) => {
  if (!source || fetching || original.value) return
  const t = rows?.find(t => t.id === source)
  if (!t) return
  original.value = {...t}
  Object.assign(form,{name:t.name, description:t.description, location:t.location ?? '', trip_type_id:t.trip_type_id ?? null, leader_user_id:t.leader_user_id,
    committee_group_id:t.committee_group_id, planning_group_id:t.planning_group_id ?? null, capacity:t.capacity ?? '',
    time_zone:t.time_zone, response_retention_months:t.response_retention_months})
  for (const key of bookingKeys) overrides[key] = editing
  for (const key of fields) {
    const saved = t[key]
    times[key] = saved ? wallTime(saved,t.time_zone) : ''
    offsets[key] = saved ? offsetFor(saved,t.time_zone) : undefined
  }
  if (editing) {
    onPublish.value = t.booking_opens_at === null
    form.penalty = String(t.cancellation_penalty_bps / 100)
    showPenalty.value = false
  }
  else resetDates()
  dirty.value = false
},{immediate:true})

function build(): Draft {
  const { penalty, ...details } = form
  const name = details.name.trim()
  if (!name) throw Error('Enter a trip name.')
  if (new TextEncoder().encode(name).length > 255) throw Error('The trip name is too long. Please shorten it.')
  if (!form.time_zone) throw Error('Choose a trip time zone.')
  if (details.trip_type_id && !data.value?.trip_types?.some(t => t.id === details.trip_type_id)) throw Error('Choose an available trip type.')
  if (editing && (original.value?.advertised || original.value?.state==='published') && (!details.location.trim() || !details.trip_type_id))
    throw Error('A location and trip type are required on the member schedule.')
  if (!data.value || !details.committee_group_id || !data.value.committees.some(c => c.id === details.committee_group_id))
    throw Error('Choose the committee responsible for responses.')
  if (details.planning_group_id && !data.value.committees.some(c => c.id === details.planning_group_id))
    throw Error('Choose an available planning group.')
  if (!details.leader_user_id && !details.planning_group_id)
    throw Error('Choose a trip leader or assign a planning group.')
  if (details.leader_user_id && !data.value.leaders.some(l => l.id === details.leader_user_id))
    throw Error('The saved leader is unavailable. Choose another leader.')
  const capacity = details.capacity === '' ? null : Number(details.capacity)
  if (capacity !== null && (!Number.isSafeInteger(capacity) || capacity < 1)) throw Error('Use a positive whole number for capacity.')
  if (!Number.isSafeInteger(details.response_retention_months) || details.response_retention_months < 1) {
    throw Error('Enter a positive whole number of months for answer retention.')
  }
  let instants
  try {
    instants = schedule(times,details.time_zone,offsets,onPublish.value)
  } catch (error) {
    showDates.value = true
    throw error
  }
  if (editing && original.value) {
    for (const key of fields) {
      const saved = original.value[key]
      if (saved && Math.floor(Date.parse(instants[key])/60000) === Math.floor(Date.parse(saved)/60000))
        instants[key] = saved
    }
  }
  return { ...details, name, capacity, committee_group_id:details.committee_group_id,
    cancellation_penalty_bps:basisPoints(String(penalty)), ...instants, booking_opens_at: onPublish.value ? null : instants.booking_opens_at }
}

async function save() {
  if (!session.canManageTrips || saving.value || uncertain.value) return
  problem.value = ''
  let draft
  try {
    draft = build()
    if (multiple) {
      preview.value = series(draft,repeat.value,limit.value,monthly.value)
      return
    }
    if (editing && !confirm('Save this trip and recheck its reservations?')) return
  } catch (e) {
    problem.value = e instanceof Error ? e.message : 'Check the trip details.'
    return
  }
  saving.value = true
  try {
    const result = editing ? {id:source} : await json<{ id: number }>(eventPath,signal,draft)
    if (editing) await request(eventPath + '/' + source + '/edit',signal,{...draft,version:original.value?.version})
    if (signal.aborted) return
    if (!Number.isSafeInteger(result.id) || result.id < 1) throw Error()
    dirty.value = false
    await Promise.all(['trips','trip-reservations','equipment'].map(key => cache.invalidateQueries({queryKey:[key]})))
    saving.value = false
    if (!signal.aborted) await router.replace({ path: '/admin/events/' + result.id, query: route.query })
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) {
      conflict.value = e.code === 'stale_record' || e.code === 'event_booked'
      problem.value = ({
        stale_record:'This trip changed. Reload to see the latest version. Your edits are still here.',
        event_duplicate:'A trip already uses this name and start time. Change the name or schedule.',
        event_overlap:'This leader is assigned to an overlapping trip.',
        event_booked:'Bookings are linked to this trip. Use the leader change process.',
        event_stock:'A product cannot be reserved on these dates. Your previous dates are unchanged.',
        event_closed:'This trip or its booking window has closed.',
      } as Record<string,string>)[e.code ?? ''] ?? 'Check the trip for conflicts.'
    } else if (e instanceof ApiError && e.code === 'invalid_event_assignment') {
      problem.value = 'Check the committee and choose an active leader with membership on the trip start date.'
    } else if (e instanceof ApiError && e.status === 422) {
      problem.value = 'Check the trip dates, time zone and policy settings.'
    } else if (e instanceof ApiError && e.status === 403) {
      problem.value = 'Your account cannot create trips.'
    } else {
      uncertain.value = true
      problem.value = 'The save could not be confirmed. Check Manage trips before creating another draft.'
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <v-btn prepend-icon="arrow_back" variant="text" class="mb-4"
    :to="{ path: '/admin/events', query: route.query }">Manage trips</v-btn>
  <header class="mb-5">
    <div class="eyebrow">Administration</div>
    <h1>{{ title }}</h1>
    <p v-if="multiple">Set the first trip, choose how often it runs, then preview the separate trips before creating them.</p>
    <p v-else-if="source && !editing">Choose a new name or start date. Reservations, bookings and questionnaires stay with the original.</p>
    <p v-else-if="!editing">Save a draft, reserve products and choose a questionnaire before publishing.</p>
  </header>
  <v-alert v-if="!session.canManageTrips" type="info" variant="tonal">You have read-only access to trips.</v-alert>
  <LoadState v-else :pending="isPending" :error="error" @retry="refetch()">
    <p v-if="source && !original">This trip could not be found.</p>
    <p v-else-if="editing && original?.has_bookings">Bookings are linked to this trip. Use the trip change process.</p>
    <TripBatch v-else-if="preview.length" :rows="preview" :choices="data" :signal="signal" @busy="saving = $event"
      @back="preview = []" @done="dirty = false" />
    <p v-else-if="!policy && !choices.isFetching.value">Could not load booking defaults. <v-btn @click="refetch">Retry</v-btn></p>
    <form v-else-if="data && policy" @submit.prevent="save">
      <fieldset class="stack" :disabled="saving || uncertain">
        <v-card class="pa-5 stack">
          <h2>{{ multiple ? 'Series schedule' : 'Trip dates' }}</h2>
          <div class="schedule-grid">
            <div v-for="field in tripFields" :key="field.key">
              <v-text-field v-model="times[field.key]" type="datetime-local" required
                :label="multiple ? (field.key==='starts_at' ? 'First trip start' : 'First trip finish') : field.label"
                :error-messages="times[field.key] && !field.choices.length ? 'This local time does not exist.' : ''"
                @update:model-value="delete offsets[field.key]" />
              <v-select v-if="field.choices.length > 1" v-model="offsets[field.key]" :items="field.choices"
                :label="field.label + ' offset'" class="mt-3" hint="This time occurs twice. Choose an offset." persistent-hint />
            </div>
          </div>
          <template v-if="multiple">
            <div class="schedule-grid align-start">
              <v-select v-model="period" label="Repeat period" :items="periods" />
              <v-text-field v-if="customInterval" v-model.number="interval" :label="monthly ? 'Every (months)' : 'Every (weeks)'" type="number" min="1" max="52" required />
              <v-text-field v-if="byDate" v-model="until" label="Last departure on or before" type="date" required :min="times.starts_at.slice(0,10)" />
              <v-text-field v-else v-model.number="count" label="Number of trips" type="number" min="1" max="100" step="1" required
                hint="Include the first trip. Up to 100 in total." persistent-hint />
            </div>
            <div class="actions">
              <v-btn variant="text" color="primary" @click="byDate = !byDate">{{ byDate ? 'Use a trip count' : 'Use an end date' }}</v-btn>
            </div>
            <div class="pa-4 rounded-lg bg-background" role="status">
              <strong>{{ summary }}</strong>
              <p v-if="monthly">Months without this date are flagged in the preview.</p>
              <p>Each trip keeps the first trip's duration and local times. You can skip dates before saving.</p>
            </div>
          </template>
          <v-autocomplete v-model="form.time_zone" :items="zones" variant="outlined"
            density="comfortable" hide-details label="Trip time zone" />
        </v-card>
        <v-card class="pa-5 stack">
          <h2>{{ multiple ? 'Details for every trip' : 'Trip details' }}</h2>
          <v-text-field v-model="form.name" label="Trip name" required maxlength="255" />
          <div class="schedule-grid">
            <v-text-field v-model="form.location" label="Location" maxlength="255" />
            <v-select v-model="form.trip_type_id" label="Trip type" :items="data.trip_types || []" item-title="name" item-value="id" />
          </div>
          <p>Enter location and trip type before advertising or opening bookings.</p>
          <v-textarea v-model="form.description" label="Description" variant="outlined" rows="3" auto-grow hide-details />
          <div class="filters">
            <v-autocomplete clearable v-model="form.leader_user_id" label="Trip leader" :items="data.leaders"
              item-title="name" item-value="id" variant="outlined" density="comfortable" hide-details />
            <v-select v-model="form.committee_group_id" label="Committee" :items="data.committees"
              item-title="name" item-value="id" />
          </div>
          <div class="schedule-grid">
            <v-select v-model="form.planning_group_id" label="Planning group" item-title="name" item-value="id"
              :items="data.committees" clearable />
            <v-text-field v-model="form.capacity" type="number" min="1" step="1" label="Participant limit (optional)" />
          </div>
          <p>Choose a planning group when the leader is unknown. The committee controls post-trip access to responses. Planning alone gives no access. Product stock limits still apply.</p>
          <v-alert v-if="!data.committees.length" variant="tonal" type="warning">Set up a committee first.</v-alert>
        </v-card>
        <v-card class="pa-5 stack">
          <div class="actions">
            <h2>Booking policy</h2>
            <v-btn variant="tonal" color="primary" :aria-expanded="showDates" aria-controls="booking-dates"
              @click="showDates = !showDates">{{ showDates ? 'Hide dates' : 'Adjust dates' }}</v-btn>
          </div>
          <p v-if="multiple">Dates below apply to the first trip. They move with each departure.</p>
          <div class="policy-grid">
            <div v-for="field in bookingFields" :key="field.key">
              <div class="eyebrow">{{ field.label }}</div>
              <strong v-if="times[field.key] && !(field.key === 'booking_opens_at' && onPublish)">{{ localLabel(times[field.key]) }}</strong>
              <p>{{ rule(field.key) }}</p>
            </div>
          </div>
          <p v-if="bookingClosed" class="text-error">The booking window has already closed. Adjust the closing date before opening bookings.</p>
          <p>Agree any changes to the closing date with the trip leader.</p>
          <div id="booking-dates" v-show="showDates" class="stack">
            <v-checkbox v-if="!published" :model-value="onPublish" label="Open bookings on publication" hide-details
              @update:model-value="onPublish = !!$event; overrideDate('booking_opens_at','')" />
            <div class="schedule-grid">
              <div v-for="field in bookingFields.filter(f => !onPublish || f.key!=='booking_opens_at')" :key="field.key">
                <v-text-field :model-value="times[field.key]" type="datetime-local" :required="showDates" :label="field.label"
                  :error-messages="times[field.key] && !field.choices.length ? 'This local time does not exist.' : ''"
                  @update:model-value="overrideDate(field.key,$event)" />
                <v-select v-if="field.choices.length > 1" v-model="offsets[field.key]" :items="field.choices"
                  :label="field.label + ' offset'" class="mt-3" hint="This time occurs twice. Choose an offset." persistent-hint />
              </div>
            </div>
            <p>Custom dates stay fixed when you change the start of {{ multiple ? 'the first trip' : 'this trip' }}.</p>
            <div><v-btn variant="text" :disabled="!times.starts_at" @click="resetDates">Restore default dates</v-btn></div>
          </div>
          <v-divider />
          <div class="actions">
            <div class="record-body">
              <h3>Late cancellation penalty</h3>
              <p v-if="!showPenalty"><strong>{{ form.penalty }}%</strong> · {{ Number(form.penalty) === policy.cancellation_penalty_bps / 100 ? 'Club default' : 'Saved trip rate' }}</p>
              <p v-if="multiple">Applies to each new trip in this series.</p>
            </div>
            <v-btn v-if="!showPenalty" variant="tonal" color="primary" @click="showPenalty = true">Adjust penalty</v-btn>
          </div>
          <div v-if="showPenalty" class="stack">
            <v-text-field v-model="form.penalty" label="Late penalty (%)" inputmode="decimal" required autofocus
              :error-messages="penaltyError(form.penalty)" />
            <div><v-btn variant="text" color="primary" @click="usePolicyPenalty">Use club default ({{ policy.cancellation_penalty_bps / 100 }}%)</v-btn></div>
          </div>
          <p>After the cancellation cutoff the late penalty applies. From the start of the trip the full fee applies unless the committee approves an exception.</p>
        </v-card>
        <v-card class="pa-5 stack">
          <h2>Questionnaire privacy</h2>
          <p>How long should the club keep participants' private questionnaire answers after this trip ends?</p>
          <v-text-field v-model.number="form.response_retention_months" type="number" required min="1" step="1"
            label="Months after the trip" />
          <p>Only the response committee can read answers after the trip. Answers become eligible for deletion after this period. An open dispute pauses deletion. Booking and payment records are kept separately.</p>
        </v-card>
      </fieldset>
      <v-alert v-if="problem" class="mt-4" type="error" variant="tonal">{{ problem }}</v-alert>
      <div class="actions mt-5">
        <v-btn type="submit" color="primary" :loading="saving"
          :disabled="uncertain || conflict || !data.committees.length">{{ multiple ? 'Preview series' : editing ? 'Save trip changes' : 'Save trip draft' }}</v-btn>
        <v-btn v-if="editing && (conflict || uncertain)" @click="refetch">Reload trip</v-btn>
        <v-btn variant="text" :to="{ path: '/admin/events', query: route.query }">Cancel</v-btn>
      </div>
    </form>
  </LoadState>
</template>
