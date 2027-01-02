<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { ApiError, collection, json, request } from './api'
import { useSession } from './session'
import { eventPath, publicationIssues, type AdminEvent, type Reservation } from './tripAdmin'
import { stateLabel } from './tripPlanning'
import { useTripAdmin } from './useTripAdmin'
import LoadState from './LoadState.vue'

const session = useSession()
const cache = useQueryClient()
const route = useRoute()
const id = Number(route.params.id)
const path = eventPath + '/' + id
const owner = session.user!.user_id
const product = ref<number | null>(null)
const variants = ref<number[]>([])
const required = ref(true)
const revision = ref<number | null>(null)
const message = ref('')
const problem = ref('')
const feedback = ref<HTMLElement>()
const blocked = ref(false)
const dirty = computed(() => product.value !== null || revision.value !== null || !required.value)
const { choices, saving, signal } = useTripAdmin(dirty)
const { data: options } = choices
const events = useQuery({
  queryKey: ['trips', owner, true],
  queryFn: ({ signal }) => collection<AdminEvent>(eventPath, signal),
  staleTime: 0,
})
const products = useQuery({
  queryKey: ['trip-reservations', owner, id],
  queryFn: ({ signal }) => json<Reservation[]>(path + '/products', signal),
  staleTime: 0,
})
const event = computed(() => events.data.value?.find(t => t.id === id))
const reserved = computed(() => products.data.value || [])
const available = computed(() => options.value?.products.filter(p => !reserved.value.some(r => r.id === p.id)) || [])
const selection = computed(() => available.value.find(p => p.id === product.value))
const volunteers = useQuery({
  queryKey: ['trip-volunteers',owner,id],
  enabled: computed(() => !!event.value?.advertised),
  queryFn: ({signal}) => collection<{id:number;name:string}>(path + '/volunteers',signal),
  staleTime: 0,
})
const queries = [events, products, choices]
const loading = computed(() => queries.some(q => q.isFetching.value))
const failure = computed(() => events.error.value || products.error.value || choices.error.value)
const issues = computed(() => event.value && options.value
  ? publicationIssues(event.value, reserved.value, options.value, revision.value, Date.now()) : [])
const editable = computed(() => session.canManageTrips && event.value?.state === 'draft')
const locked = computed(() => saving.value || blocked.value || loading.value || !!failure.value)
watch(product, () => { variants.value = [] })
watch([problem, message], () => {
  if (!feedback.value) return
  feedback.value.focus({ preventScroll: true })
  feedback.value.scrollIntoView({ block: 'center' })
}, { flush: 'post' })

function local(value: string) {
  return new Intl.DateTimeFormat('en-NZ', {
    timeZone: event.value!.time_zone, dateStyle: 'medium', timeStyle: 'short',
  }).format(new Date(value))
}
function resetProduct() {
  product.value = null
  required.value = true
  variants.value = []
}
async function refresh() {
  if (saving.value || (dirty.value && !window.confirm('Discard your selections and load the latest trip?'))) return
  resetProduct()
  revision.value = null
  message.value = problem.value = ''
  blocked.value = false
  await Promise.all(queries.map(q => q.refetch()))
  if (event.value?.advertised) await volunteers.refetch()
}
async function change(action:'advertise'|'unlist'|'cancel') {
  const t = event.value
  if (!t || locked.value || dirty.value || !session.canManageTrips) return
  const question = {
    advertise:'Show this trip on the member schedule as planned? Booking stays closed.',
    unlist:'Remove this notice from the member schedule? The draft will remain.',
    cancel:'Cancel this trip and release its reserved dates? This cannot be undone.',
  }[action]
  if (!confirm(question)) return
  saving.value = true
  problem.value = message.value = ''
  try {
    await request(path + '/' + action,signal,{version:t.version})
    message.value = action === 'cancel' ? 'Trip cancelled.' : action === 'unlist' ? 'Notice removed.' : 'Trip advertised to members.'
    await Promise.all(['trips','trip-reservations','equipment'].map(key => cache.invalidateQueries({queryKey:[key]})))
  } catch (e) {
    blocked.value = true
    problem.value = e instanceof ApiError && e.code === 'event_booked' ? 'This trip has bookings. Contact the leader to propose a change.' : 'Could not confirm this change. Reload the trip to check its current status.'
  } finally {saving.value = false}
}
async function apply(kind: 'reserve' | 'publish') {
  const t = event.value
  if (locked.value || !editable.value || !t || !options.value) return
  const item = selection.value
  problem.value = message.value = ''
  if (kind === 'reserve') {
    if (!item || !variants.value.length || variants.value.some(v => !item.variants.some(o => o.id === v))) {
      problem.value = 'Choose a product and at least one available variant.'
      return
    }
    if (!window.confirm('Reserve ' + item.name + ' for ' + t.name + '? This blocks direct hire across all variants on the reserved dates.')) return
  } else {
    const currentIssues = publicationIssues(t, reserved.value, options.value, revision.value, Date.now())
    if (currentIssues.length) {
      problem.value = currentIssues.join(' ')
      return
    }
    if (product.value !== null) {
      problem.value = 'Reserve or clear the selected product before publishing.'
      return
    }
    const questionnaire = options.value.questionnaires.find(q => q.id === revision.value)
    if (!window.confirm('Publish ' + t.name + ' with ' + questionnaire?.name + '? The selected revision will be fixed for bookings.')) return
  }
  saving.value = true
  try {
    if (kind === 'reserve') {
      const result = await json<{ reserved_dates: number }>(path + '/products', signal, {
        version:t.version, product_id: product.value, variant_ids: variants.value, required_per_participant: required.value,
      })
      if (signal.aborted) return
      resetProduct()
      message.value = item!.name + ' reserved for ' + result.reserved_dates + (result.reserved_dates === 1 ? ' date.' : ' dates.')
      await products.refetch()
      await cache.invalidateQueries({ queryKey: ['equipment'] })
    } else {
      await request(path + '/publish', signal, { questionnaire_revision_id: revision.value, version: t.version })
      if (signal.aborted) return
      revision.value = null
      message.value = 'Trip published. Members can book during the booking window.'
      await cache.invalidateQueries({ queryKey: ['trips', owner, false] })
    }
    await events.refetch()
  } catch (e) {
    if (e instanceof ApiError && e.code === 'event_product_conflict') {
      problem.value = 'This product is already assigned or overlaps an existing booking. Choose another product or reload.'
    } else if (e instanceof ApiError && e.status === 409) {
      blocked.value = true
      problem.value = 'This trip changed. Your selections are preserved. Reload before publishing.'
    } else if (e instanceof ApiError && e.status === 422) {
      problem.value = kind === 'reserve' ? 'Check the trip dates and active product variants.' :
        'Check leader membership, booking dates, required products and the questionnaire revision.'
    } else if (e instanceof ApiError && e.status === 403) {
      blocked.value = true
      problem.value = 'Your account cannot change this trip.'
    } else {
      blocked.value = true
      problem.value = 'The result could not be confirmed. Reload to check the trip before trying again.'
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="actions mb-4">
    <v-btn prepend-icon="arrow_back" variant="text" :to="{ path: '/admin/events', query: route.query }">Manage trips</v-btn>
    <v-btn prepend-icon="refresh" variant="text" :disabled="saving || loading" @click="refresh">Reload</v-btn>
  </div>
  <div class="stack">
    <div v-if="message || problem" ref="feedback" tabindex="-1">
      <v-alert v-if="problem" type="error" variant="tonal">
        {{ problem }} <v-btn variant="text" @click="refresh">Reload trip</v-btn>
      </v-alert>
      <v-alert v-else type="success" variant="tonal" role="status">{{ message }}</v-alert>
    </div>
    <LoadState :pending="loading && !saving" :error="failure" @retry="refresh">
      <v-alert v-if="!event" type="warning" variant="tonal">Trip unavailable. Return to Manage trips.</v-alert>
      <template v-else-if="options">
        <v-card class="pa-5 stack">
          <div class="actions">
            <div class="eyebrow">Trip #{{ event.id }}</div>
            <v-chip color="primary">{{ stateLabel(event) }}</v-chip>
          </div>
          <h1>{{ event.name }}</h1>
          <p v-if="event.description" class="description">{{ event.description }}</p>
          <dl class="trip-facts">
            <dt>Location</dt><dd>{{ event.location || 'To be confirmed' }}</dd>
            <dt>Trip type</dt><dd>{{ options.trip_types?.find(t => t.id === event!.trip_type_id)?.name || 'To be confirmed' }}</dd>
            <dt>Trip dates</dt><dd>{{ local(event.starts_at) }} – {{ local(event.ends_at) }}</dd>
            <dt>Bookings</dt><dd>{{ event.booking_opens_at ? local(event.booking_opens_at) : 'On publication' }} – {{ local(event.booking_closes_at) }}</dd>
            <dt>Time zone</dt><dd>{{ event.time_zone }}</dd>
            <dt>Leader</dt><dd>{{ event.leader_user_id ? options.leaders.find(l => l.id === event!.leader_user_id)?.name || 'Unavailable' : 'Seeking a leader' }}</dd>
            <dt>Planning group</dt><dd>{{ options.committees.find(c => c.id === event!.planning_group_id)?.name || 'None' }}</dd>
            <dt>Capacity</dt><dd>{{ event.capacity ?? 'Product stock limits' }}</dd>
            <dt>Committee</dt><dd>{{ options.committees.find(c => c.id === event!.committee_group_id)?.name || 'Unavailable' }}</dd>
            <dt>Late cancellation</dt><dd>{{ event.cancellation_penalty_bps / 100 }}% after {{ local(event.cancellation_cutoff_at) }}</dd>
            <dt>Questionnaire privacy</dt><dd>Private answers are due for deletion {{ event.response_retention_months }} months after the trip ends. Open disputes pause deletion.</dd>
            <template v-if="event.questionnaire_revision_id">
              <dt>Questionnaire</dt>
              <dd>{{ options.questionnaires.find(q => q.id === event!.questionnaire_revision_id)?.name || 'Revision #' + event.questionnaire_revision_id }}</dd>
            </template>
          </dl>
          <div v-if="session.canManageTrips" class="actions justify-start">
            <v-btn variant="tonal" :to="{path:'/admin/events/' + id + '/copy',query:route.query}" prepend-icon="content_copy">Duplicate trip</v-btn>
            <template v-if="!event.has_bookings && !['cancelled','completed'].includes(stateLabel(event) || '')">
              <v-btn color="primary" :to="{path:'/admin/events/' + id + '/edit',query:route.query}" prepend-icon="edit">Edit trip</v-btn>
              <v-btn variant="text" color="error" :disabled="locked || dirty" @click="change('cancel')">Cancel trip</v-btn>
            </template>
          </div>
          <p v-if="event.has_bookings">This trip has bookings. The leader can notify participants under Trip updates.</p>
        </v-card>
        <v-card v-if="event.state === 'draft'" class="pa-5 stack">
          <h2>Member notice</h2>
          <p>Advertise a planned trip while organising the leader, products and questionnaire. Members can volunteer when no leader is assigned.</p>
          <p v-if="!event.location || !event.trip_type_id">Set the location and trip type in Edit trip first.</p>
          <div v-if="editable">
            <v-btn variant="tonal" :disabled="locked || dirty || (!event.advertised && (!event.location || !event.trip_type_id || Date.parse(event.starts_at)<=Date.now()))" @click="change(event.advertised ? 'unlist' : 'advertise')">
              {{ event.advertised ? 'Remove notice' : 'Advertise trip' }}
            </v-btn>
          </div>
          <template v-if="event.advertised">
            <h3>Volunteer leaders</h3>
            <LoadState :pending="volunteers.isPending.value" :error="volunteers.error.value" @retry="volunteers.refetch()">
              <p v-if="!volunteers.data.value?.length">No volunteers yet.</p>
              <p v-for="person in volunteers.data.value" :key="person.id">{{ person.name }} · #{{ person.id }}</p>
              <p v-if="editable && volunteers.data.value?.length">Choose the volunteer in Edit trip. Membership and scheduling will be checked before assignment.</p>
            </LoadState>
          </template>
        </v-card>
        <v-card class="pa-5 stack">
          <h2>Reserved products</h2>
          <p v-if="!reserved.length">No products reserved yet.</p>
          <div v-for="r in reserved" :key="r.id" class="actions">
            <strong>{{ r.name }}</strong>
            <span>{{ r.reserved_dates }} {{ r.reserved_dates === 1 ? 'date' : 'dates' }} · {{ r.required_per_participant ? 'Required' : 'Optional' }}</span>
          </div>
          <template v-if="editable">
            <v-divider />
            <p v-if="!available.length">No more dated products are available to reserve.</p>
            <template v-else>
              <div class="schedule-grid">
                <v-select v-model="product" label="Product" :items="available" item-title="name" item-value="id" clearable :disabled="locked" />
                <v-select v-model="variants" label="Available variants" :items="selection?.variants || []"
                  item-title="name" item-value="id" :disabled="!selection || locked" multiple chips />
              </div>
              <v-checkbox v-model="required" :disabled="locked" label="Required for each participant" hide-details />
              <div class="actions">
                <v-btn color="primary" variant="tonal" :disabled="locked || !selection || !variants.length"
                  @click="apply('reserve')">Reserve product</v-btn>
                <v-btn v-if="product !== null" variant="text" :disabled="locked" @click="resetProduct">Clear selection</v-btn>
              </div>
            </template>
          </template>
        </v-card>
        <v-card v-if="editable" class="pa-5 stack">
          <h2>Publish trip</h2>
          <v-select v-model="revision" label="Questionnaire revision" :items="options.questionnaires"
            item-title="name" item-value="id" :disabled="locked" />
          <p v-if="!options.questionnaires.length">Publish a questionnaire in the TM2 library first.</p>
          <ul v-if="issues.length" class="ml-5"><li v-for="issue in issues" :key="issue">{{ issue }}</li></ul>
          <p v-else>The server will recheck the leader's membership, booking window and product eligibility at publication.</p>
          <div><v-btn color="primary" :disabled="locked || !!issues.length" @click="apply('publish')">Publish trip</v-btn></div>
        </v-card>
      </template>
    </LoadState>
  </div>
</template>
