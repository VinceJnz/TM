<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { dateAt, dateLabel, type Trip } from './domain'
import { shiftDay } from './membership'

const props = defineProps<{ month: string; trips: Trip[] }>()
const emit = defineEmits<{ month: [value:string]; day: [value:string] }>()
const selected = ref('')
const first = computed(() => props.month + '-01')
const next = computed(() => shiftDay(first.value,31).slice(0,7))
const previous = computed(() => shiftDay(first.value,-1).slice(0,7))
const label = computed(() => new Date(first.value).toLocaleDateString('en-NZ',{month:'long',year:'numeric',timeZone:'UTC'}))
const days = computed(() => {
  const offset = (new Date(first.value).getUTCDay()+6)%7
  const intervals = props.trips.map(t => ({
    name:t.name, start:dateAt(t.starts_at,t.time_zone), end:dateAt(t.ends_at,t.time_zone),
  }))
  const cells = []
  for (let i=0;i<31;i++) {
    const date = shiftDay(first.value,i)
    if (!date.startsWith(props.month)) break
    const names = intervals.filter(t => t.start<=date && t.end>=date).map(t => t.name)
    cells.push({date,names,column:i === 0 ? offset+1 : undefined})
  }
  return cells
})
function pick(date:string) {
  selected.value = selected.value === date ? '' : date
  emit('day',selected.value)
}
watch(() => props.month,() => pick(''))
</script>
<template>
  <v-card class="pa-3 mb-4">
    <div class="actions mb-3">
      <v-btn icon="chevron_left" variant="text" aria-label="Previous month" @click="emit('month',previous)" />
      <h2>{{ label }}</h2>
      <v-btn icon="chevron_right" variant="text" aria-label="Next month" @click="emit('month',next)" />
    </div>
    <div class="month">
      <strong v-for="d in ['Mo','Tu','We','Th','Fr','Sa','Su']" :key="d">{{ d }}</strong>
      <button v-for="(d,i) in days" :key="d.date" :style="{gridColumnStart:d.column}" :disabled="!d.names.length"
        :aria-label="dateLabel(d.date) + ' · ' + d.names.join(', ')" :aria-pressed="selected === d.date" @click="pick(d.date)">
        {{ i+1 }}<span v-if="d.names.length"><b>{{ d.names.length }}</b> <small>{{ d.names[0] }}</small></span>
      </button>
    </div>
    <p class="mt-3 text-body-2" role="status">
      {{ selected ? 'Showing trips on ' + dateLabel(selected) + '. Select again to clear.' : 'Select a day to see its trips below. Numbers show how many trips run that day.' }}
    </p>
  </v-card>
</template>
<style scoped>
.month { display:grid; grid-template-columns:repeat(7,minmax(0,1fr)); gap:3px; text-align:center }
button { padding:5px; min-height:62px; border-radius:8px; background:rgb(var(--v-theme-primary)/.10); text-align:left; color:rgb(var(--v-theme-primary)); font-weight:700 }
button:disabled { background:rgb(var(--v-theme-on-surface)/.04); color:inherit; font-weight:400 }
button[aria-pressed=true],button:enabled:hover { background:rgb(var(--v-theme-primary)); color:rgb(var(--v-theme-on-primary)) }
button:focus-visible { outline:3px solid currentColor; outline-offset:2px }
span { display:block; overflow:hidden; text-overflow:ellipsis; white-space:nowrap }
b { font-size:.75rem; display:inline-block; border:1px solid; border-radius:12px; min-width:20px; text-align:center }
@media (max-width:760px) { small {display:none} button {text-align:center; padding:2px} h2 {font-size:1rem} }
</style>
