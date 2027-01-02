<script setup lang="ts">
import { Resources } from './resources.ts'
import { computed, ref, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { json, request } from './api'
import { useSession } from './session'
import { useEditor } from './admin'
import LoadState from './LoadState.vue'

const colors = ['primary','background','surface','text'] as const
const art = ['logo','icon'] as const
const fonts = { system: 'system-ui', sans: 'Arial, sans-serif', serif: 'Georgia, serif' }
interface Theme {
  name: string; primary: string; background: string; surface: string; text: string
  font: keyof typeof fonts; logo?: string; icon?: string
}
interface Settings { version: number; theme: Theme; canRestore: boolean }
const session = useSession()
const writable = computed(() => session.can(Resources.siteAppearance,'PUT'))
const { busy, dirty, error: problem, run, discard } = useEditor()
const draft = ref<Theme>()
const version = ref(0)
const { data, isPending, error, refetch } = useQuery({
  queryKey: ['appearance', session.user?.user_id], staleTime: 0,
  queryFn: ({ signal }) => json<Settings>('/siteAppearance',signal),
})
function reset() {
  if (!data.value) return
  draft.value = { ...data.value.theme }
  version.value = data.value.version
  dirty.value = false
  problem.value = ''
}
watch(data, () => { if (!dirty.value) reset() }, { immediate: true })
function luminance(color: string) {
  const [r,g,b] = [1,3,5].map(i => {
    const c = parseInt(color.slice(i,i+2),16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126*r + 0.7152*g + 0.0722*b + 0.05
}
const contrast = computed(() => {
  const t = draft.value
  if (!t) return 0
  return Math.min(...[[t.primary,'#ffffff'],[t.primary,t.surface],[t.primary,t.background],
    [t.text,t.background],[t.text,t.surface]].map(([a,b]) => {
    const ratio = luminance(a)/luminance(b)
    return Math.max(ratio,1/ratio)
  }))
})
function preview(raw: string) { return 'data:image/' + (raw.startsWith('/9j/') ? 'jpeg' : 'png') + ';base64,' + raw }
function upload(e: Event, name: 'logo' | 'icon') {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  const max = name === 'logo' ? 1024 : 256
  if (!['image/jpeg','image/png'].includes(file.type) || file.size > (name === 'logo' ? 256 : 32)*1024) {
    problem.value = 'Choose a PNG or JPEG within the size limit.'
    return
  }
  void run(async () => {
    const image = await createImageBitmap(file)
    const fits = image.width <= max && image.height <= max
    image.close()
    if (!fits) { problem.value = 'Image exceeds ' + max + ' pixels per side.'; return }
    const bytes = new Uint8Array(await file.arrayBuffer())
    let encoded = ''
    for (const byte of bytes) encoded += String.fromCharCode(byte)
    draft.value![name] = btoa(encoded)
    dirty.value = true
  })
}
function publish(action: string) {
  if (!writable.value || !confirm('Publish ' + (action === 'publish' ? 'this preview' : action === 'restore' ? 'the previous revision' : 'the default theme') + ' for everyone?')) return
  void run(async () => {
    await request('/siteAppearance',undefined,{ version: version.value, action, theme: action === 'publish' ? draft.value : {} },'PUT')
    dirty.value = false
    busy.value = false
    window.location.reload()
  })
}
</script>
<template>
  <div class="stack">
    <h1>Appearance</h1>
    <LoadState :pending="isPending" :error="error" @retry="refetch()">
      <form v-if="draft" class="stack" @submit.prevent="publish('publish')" @input="dirty = true">
        <v-card class="pa-5" :style="{ background: draft.background, color: draft.text, fontFamily: fonts[draft.font] }">
          <div class="eyebrow" :style="{ color: draft.primary }">Preview · Revision {{ version }}</div>
          <div class="pa-4 mt-3 rounded-lg" :style="{ background: draft.surface }">
            <div class="actions">
              <img v-if="draft.logo" :src="preview(draft.logo)" alt="Logo" style="max-width:100%;max-height:56px">
              <h2>{{ draft.name }}</h2>
            </div>
            <p class="my-3">Plan your next club trip.</p>
            <span class="d-inline-block px-5 py-2 rounded-pill" :style="{ background: draft.primary, color: 'white' }">Explore trips</span>
          </div>
        </v-card>
        <fieldset class="schedule-grid" :disabled="busy || !writable">
          <v-text-field v-model="draft.name" label="Club name" maxlength="80" required />
          <v-select v-model="draft.font" label="Font" :items="Object.keys(fonts)" :disabled="busy || !writable" @update:model-value="dirty = true" />
          <v-text-field v-for="key in colors" :key="key" v-model="draft[key]" :label="key" type="color" :suffix="draft[key]" />
          <div v-for="key in art" :key="key">
            <label>{{ key === 'logo' ? 'Logo · 256 KiB, 1024 px' : 'Browser icon · 32 KiB, 256 px' }}
              <input type="file" accept="image/png,image/jpeg" class="d-block w-100 my-3" @change="upload($event,key)">
            </label>
            <div v-if="draft[key]" class="actions"><img :src="preview(draft[key]!)" :alt="key" width="32">
              <v-btn v-if="writable" variant="text" :disabled="busy" @click="draft[key] = ''; dirty = true">Remove {{ key }}</v-btn></div>
          </div>
        </fieldset>
        <v-alert :type="contrast >= 4.5 ? 'success' : 'warning'" variant="tonal">
          Minimum contrast {{ contrast.toFixed(2) }} to 1. All pairs must reach 4.5 to 1.
        </v-alert>
        <v-alert v-if="problem" type="error">{{ problem }}</v-alert>
        <div class="actions" v-if="writable">
          <v-btn type="submit" color="primary" :disabled="busy || contrast < 4.5">Publish</v-btn>
          <v-btn v-if="data?.canRestore" variant="tonal" :disabled="busy" @click="publish('restore')">Restore previous</v-btn>
          <v-btn variant="text" :disabled="busy" @click="publish('defaults')">Use defaults</v-btn>
          <v-btn variant="text" :disabled="busy" @click="async () => { if (discard() && !(await refetch()).error) reset() }">Reload</v-btn>
        </div>
      </form>
    </LoadState>
  </div>
</template>
