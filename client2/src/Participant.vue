<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { json } from './api'
import { money } from './domain'
import { collectAnswers, selectChoices, type Answers, type EventForm, type Offer } from './booking'
import { useSession } from './session'

interface Account { id: number; name: string }
const props = defineProps<{ form: EventForm; first: boolean }>()
const session = useSession()
const mode = ref(props.first ? 'Myself' : 'Club account')
const start = ref(props.form.starts_on)
const end = ref(props.form.ends_on)
const name = ref('')
const birth = ref('')
const account = ref<Account | null>(null)
const search = ref('')
const matches = ref<Account[]>([])
const looking = ref(false)
const lookupFailed = ref(false)
const retry = ref(0)
const answers = ref<Answers>({})
const offers = ref<Offer[]>([])
const selected = ref<Record<number, number | null>>({})
const busy = ref(false)
const failure = ref(false)
const checked = ref(false)

watch([search, mode, retry], ([text, kind], _, cleanup) => {
  matches.value = []
  looking.value = lookupFailed.value = false
  if (kind !== 'Club account' || account.value || text.trim().length < 2) return
  const controller = new AbortController()
  looking.value = true
  const delay = setTimeout(async () => {
    try {
      const rows = await json<Account[]>('/tm2/booking-participants?q=' + encodeURIComponent(text.trim()), controller.signal)
      if (!controller.signal.aborted) matches.value = rows
    } catch {
      if (!controller.signal.aborted) lookupFailed.value = true
    } finally {
      if (!controller.signal.aborted) looking.value = false
    }
  }, 300)
  cleanup(() => { clearTimeout(delay); controller.abort() })
})

function identity() {
  if (mode.value === 'Myself') return { account_id: session.user!.user_id }
  if (mode.value === 'Club account') {
    if (!account.value) throw Error('Select an account from the search results.')
    return { account_id: account.value.id }
  }
  if (!birth.value || !name.value.trim()) throw Error('Enter a guest name and birth date.')
  return { display_name: name.value.trim(), birth_date: birth.value }
}

let current: AbortController | undefined
onBeforeUnmount(() => current?.abort())
async function loadOffers() {
  current?.abort()
  const controller = new AbortController()
  current = controller
  offers.value = []
  selected.value = {}
  checked.value = false
  busy.value = true
  failure.value = false
  try {
    const rows = await json<Offer[]>('/tm2/events/' + props.form.id + '/participant-offers', controller.signal, identity())
    if (!controller.signal.aborted) {
      offers.value = rows
      checked.value = true
    }
  } catch {
    if (!controller.signal.aborted) failure.value = true
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
watch([mode, account, name, birth], () => {
  current?.abort()
  answers.value = {}
  selected.value = {}
  offers.value = []
  checked.value = busy.value = failure.value = false
  if (mode.value === 'Myself' || (mode.value === 'Club account' && account.value)) void loadOffers()
}, { immediate: true })

const products = computed(() => [...new Map(offers.value.map(o => [o.product_id, o])).values()])
function rates(product: number) {
  return offers.value.filter(o => o.product_id === product).map(o => ({
    title: o.variant_name + ' · ' + money(o.price_minor, o.currency) + ' / ' + o.charge_unit,
    value: o.id,
  }))
}
function read() {
  if (start.value >= end.value) throw Error('The end date must be after the start.')
  return { ...identity(), start_date: start.value, end_date: end.value,
    choices: selectChoices(offers.value, selected.value),
    answers: collectAnswers(props.form.questions, answers.value) }
}
defineExpose({ read })
</script>

<template>
  <div class="stack">
    <v-select v-model="mode" label="Participant type" :items="['Myself', 'Club account', 'Guest']" />
    <template v-if="mode === 'Club account'">
      <v-autocomplete v-model="account" v-model:search="search" label="Find a club account"
        :items="matches" item-title="name" item-value="id" :loading="looking" no-filter
        variant="outlined" hide-details clearable return-object
        :no-data-text="search.length < 2 ? 'Type at least two letters' : 'No matches'"
        @input="account = null" />
      <v-alert v-if="lookupFailed" type="error" variant="tonal">
        Search unavailable. <v-btn @click="retry++">Retry</v-btn>
      </v-alert>
    </template>
    <template v-else-if="mode === 'Guest'">
      <div class="filters">
        <v-text-field v-model="name" required label="Guest name" />
        <v-text-field v-model="birth" type="date" required label="Birth date" />
      </div>
      <v-btn variant="tonal" :disabled="!name.trim() || !birth || busy" @click="loadOffers">Check guest rates</v-btn>
    </template>
    <p v-else>{{ session.user?.name }}</p>
    <div class="filters">
      <v-text-field v-model="start" label="First day" type="date" :min="form.starts_on" :max="form.ends_on" required />
      <v-text-field v-model="end" label="End date (exclusive)" type="date" :min="form.starts_on" :max="form.ends_on" required />
    </div>
    <div v-if="busy" role="status">Looking up eligible prices…</div>
    <v-alert v-else-if="failure" type="error" variant="tonal">
      Could not check rates. <v-btn @click="loadOffers">Retry</v-btn>
    </v-alert>
    <template v-else-if="products.length">
      <v-select v-for="product in products" :key="product.product_id" v-model="selected[product.product_id]"
        :label="product.product_name + (product.required_per_participant ? ' *' : ' (optional)')"
        :items="rates(product.product_id)" :clearable="!product.required_per_participant" />
      <template v-for="q in form.questions" :key="q.key">
        <v-text-field v-if="q.type === 'text'" v-model="answers[q.key]" :required="q.required"
          :label="q.label + (q.required ? ' *' : '')" />
        <v-select v-else v-model="answers[q.key]" :label="q.label + (q.required ? ' *' : '')"
          :items="q.type === 'yes_no' ? [{title:'Yes', value:true}, {title:'No', value:false}] : q.options"
          :multiple="q.type === 'multiple_choice'" clearable />
      </template>
    </template>
    <p v-else-if="checked" role="status">No eligible rates for this participant.</p>
  </div>
</template>
