<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useQueryClient } from '@tanstack/vue-query'
import { ApiError, json } from './api'
import { useSession } from './session'
import { basisPoints, eventPath, occurrences, schedule, timeFields } from './tripAdmin'
import { useTripAdmin } from './useTripAdmin'
import LoadState from './LoadState.vue'

const session = useSession()
const router = useRouter()
const route = useRoute()
const cache = useQueryClient()
const dirty = ref(false)
const { choices, saving, signal } = useTripAdmin(dirty)
const { data, isPending, error, refetch } = choices
const problem = ref('')
const uncertain = ref(false)
const form = reactive({
  name: '', description: '', leader_user_id: null as number | null,
  committee_group_id: null as number | null, time_zone: 'Pacific/Auckland',
  response_retention_months: 6, penalty: '0',
})
const times = reactive({ starts_at: '', ends_at: '', booking_opens_at: '', booking_closes_at: '', cancellation_cutoff_at: '' })
const offsets = reactive<Partial<typeof times>>({})
const zones = [...new Set(['Pacific/Auckland', 'UTC', ...Intl.supportedValuesOf('timeZone')])]
const fields = Object.keys(timeFields) as (keyof typeof times)[]
const options = computed(() => fields.map(key => ({
  key, label: timeFields[key], choices: occurrences(times[key], form.time_zone),
})))
watch([form, times, offsets], () => { dirty.value = true })
watch(() => form.time_zone, () => {
  for (const key of fields) delete offsets[key]
})

function build() {
  const { penalty, ...details } = form
  const name = details.name.trim()
  if (!name) throw Error('Enter a trip name.')
  if (new TextEncoder().encode(name).length > 255) throw Error('The trip name is too long. Please shorten it.')
  if (!form.time_zone) throw Error('Choose a trip time zone.')
  if (!data.value?.leaders.some(l => l.id === details.leader_user_id) ||
      !data.value.committees.some(c => c.id === details.committee_group_id)) {
    throw Error('Choose an available leader and committee.')
  }
  if (!Number.isSafeInteger(details.response_retention_months) || details.response_retention_months < 1) {
    throw Error('Enter a positive whole number of months for answer retention.')
  }
  return { ...details, name, cancellation_penalty_bps: basisPoints(String(penalty)),
    ...schedule(times, details.time_zone, offsets) }
}

async function save() {
  if (!session.canManageTrips || saving.value || uncertain.value) return
  problem.value = ''
  let draft
  try {
    draft = build()
  } catch (e) {
    problem.value = e instanceof Error ? e.message : 'Check the trip details.'
    return
  }
  saving.value = true
  try {
    const result = await json<{ id: number }>(eventPath, signal, draft)
    if (signal.aborted) return
    if (!Number.isSafeInteger(result.id) || result.id < 1) throw Error()
    dirty.value = false
    await cache.invalidateQueries({ queryKey: ['trips', session.user!.user_id, true] })
    saving.value = false
    if (!signal.aborted) await router.replace({ path: '/admin/events/' + result.id, query: route.query })
  } catch (e) {
    if (e instanceof ApiError && e.code === 'invalid_event_assignment') {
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
    <h1>Create trip</h1>
    <p>Save a draft, reserve products and choose a questionnaire before publishing.</p>
  </header>
  <v-alert v-if="!session.canManageTrips" type="info" variant="tonal">You have read-only access to trips.</v-alert>
  <LoadState v-else :pending="isPending" :error="error" @retry="refetch()">
    <form v-if="data" @submit.prevent="save">
      <fieldset class="stack" :disabled="saving || uncertain">
        <v-card class="pa-5 stack">
          <h2>Trip details</h2>
          <v-text-field v-model="form.name" label="Trip name" required maxlength="255" />
          <v-textarea v-model="form.description" label="Description" variant="outlined" rows="3" auto-grow hide-details />
          <div class="filters">
            <v-autocomplete v-model="form.leader_user_id" label="Trip leader" :items="data.leaders"
              item-title="name" item-value="id" variant="outlined" density="comfortable" hide-details />
            <v-select v-model="form.committee_group_id" label="Committee" :items="data.committees"
              item-title="name" item-value="id" />
          </div>
          <p>The leader must be an active member on the start date. The committee handles post-trip access to responses.</p>
          <v-alert v-if="!data.leaders.length || !data.committees.length" variant="tonal" type="warning">
            An eligible leader and committee must be available before you can save a draft.
          </v-alert>
        </v-card>
        <v-card class="pa-5 stack">
          <h2>Schedule and booking window</h2>
          <p>Enter all times in the trip's time zone. The finish can be on the same day or a later date.</p>
          <v-autocomplete v-model="form.time_zone" :items="zones" variant="outlined"
            density="comfortable" hide-details label="Trip time zone" />
          <div class="schedule-grid">
            <div v-for="field in options" :key="field.key">
              <v-text-field v-model="times[field.key]" type="datetime-local" required :label="field.label"
                :error-messages="times[field.key] && !field.choices.length ? 'This local time does not exist.' : ''"
                @update:model-value="delete offsets[field.key]" />
              <v-select v-if="field.choices.length > 1" v-model="offsets[field.key]" :items="field.choices"
                :label="field.label + ' offset'" class="mt-3" hint="This time occurs twice. Choose an offset." persistent-hint />
            </div>
          </div>
        </v-card>
        <v-card class="pa-5 stack">
          <h2>Cancellation and privacy</h2>
          <div class="filters">
            <v-text-field v-model="form.penalty" label="Late penalty (%)" inputmode="decimal" required />
            <v-text-field v-model.number="form.response_retention_months" type="number" required min="1" step="1"
              label="Keep answers (months)" />
          </div>
          <p>After the cutoff the late penalty applies. From the start of the trip the full fee applies unless the committee approves an exception.</p>
        </v-card>
      </fieldset>
      <v-alert v-if="problem" class="mt-4" type="error" variant="tonal">{{ problem }}</v-alert>
      <div class="actions mt-5">
        <v-btn type="submit" color="primary" :loading="saving"
          :disabled="uncertain || !data.leaders.length || !data.committees.length">Save trip draft</v-btn>
        <v-btn variant="text" :to="{ path: '/admin/events', query: route.query }">Cancel</v-btn>
      </div>
    </form>
  </LoadState>
</template>
