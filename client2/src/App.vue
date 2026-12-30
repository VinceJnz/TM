<script setup lang="ts">
import { computed, onMounted, ref, watch, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { useDisplay } from 'vuetify'
import { useSession } from './session'
import SignIn from './SignIn.vue'

const session = useSession()
const route = useRoute()
const { smAndDown: narrow } = useDisplay()
const open = ref(!narrow.value)
const rail = ref(false)
const showLogo = ref(window.TM_BRAND?.logo)
const logoVersion = window.TM_BRAND?.version
const name = window.TM_BRAND?.name || 'Trip Manager'
const admin = computed(() => route.meta.access === 'admin')
const permitted = computed(() => route.meta.access === 'history' ? session.historyAccess.length > 0 :
  route.meta.access === 'fees' ? session.feeAccess :
  admin.value ? session.adminAccess : session.memberAccess)
const links = computed(() => [
  ...(session.memberAccess ? [
    { to: '/trips', title: 'Trips', icon: 'landscape' },
    { to: '/bookings', title: 'My bookings', icon: 'event_available' },
    { to: '/hire', title: 'Equipment hire', icon: 'backpack' },
  ] : []),
  ...(session.historyAccess.length ? [{ to: '/history', title: 'Previous records', icon: 'history' }] : []),
  ...(session.adminAccess ? [{ to: '/admin/events', title: 'Manage trips', icon: 'settings' }] : []),
  ...(session.feeAccess ? [{ to: '/admin/fees', title: 'Fees and stock', icon: 'sell' }] : []),
])
watch(narrow, small => { open.value = !small })
watch(() => route.path, async () => {
  if (narrow.value) open.value = false
  await nextTick()
  document.getElementById('content')?.focus()
})
watch(() => route.path, () => {
  document.title = (links.value.find(l => route.path.startsWith(l.to))?.title || 'Trip Manager') + ' · ' + name
}, { immediate: true })
onMounted(session.refresh)
</script>

<template>
  <v-app>
    <a class="skip" href="#content">Skip to content</a>
    <v-app-bar flat class="topbar">
      <v-app-bar-nav-icon v-if="session.user" aria-label="Toggle navigation"
        :aria-expanded="narrow ? open : !rail" @click="narrow ? open = !open : rail = !rail" />
      <div class="identity">
        <img v-if="showLogo" :src="'/site-logo?v=' + logoVersion" alt="" height="36" @error="showLogo = false">
        <v-icon v-else color="primary" size="34">terrain</v-icon>
        <span>{{ name }}</span>
      </div>
      <v-spacer />
      <v-menu v-if="session.user">
        <template #activator="{ props }">
          <v-btn v-bind="props" aria-label="Account menu" class="account">
            <v-avatar color="primary" size="34">{{ session.user.name.slice(0, 1) }}</v-avatar>
            <span v-if="!narrow" class="ml-2">{{ session.user.name }}</span>
            <v-icon>expand_more</v-icon>
          </v-btn>
        </template>
        <v-list>
          <v-list-item :title="session.user.name" subtitle="Signed in" />
          <v-divider />
          <v-list-item title="Sign out" prepend-icon="logout" :disabled="session.signingOut" @click="session.signOut" />
        </v-list>
      </v-menu>
    </v-app-bar>

    <v-navigation-drawer v-if="session.user && links.length" v-model="open"
      :mobile="narrow" :rail="!narrow && rail" :width="234" :rail-width="76">
      <v-list nav class="pa-3">
        <template v-for="link in links" :key="link.to">
          <div v-if="link.to === '/admin/events' || (!session.adminAccess && link.to === '/admin/fees') || link.to === '/trips'" class="nav-heading">
            <span v-if="narrow || !rail">{{ link.to === '/trips' ? 'Member' : 'Administration' }}</span>
          </div>
          <v-list-item :to="link.to" :title="link.title" :aria-label="link.title"
            :active="route.path === link.to || route.path.startsWith(link.to + '/')"
            :prepend-icon="link.icon" rounded="lg" color="primary" />
        </template>
      </v-list>
    </v-navigation-drawer>

    <v-main>
      <v-container id="content" tabindex="-1" class="workspace">
        <div v-if="session.state === 'loading'" role="status" class="pa-8 text-center">
          <v-progress-circular indeterminate color="primary" /> Checking your session…
        </div>
        <v-alert v-else-if="session.state === 'failed'" type="error" variant="tonal">
          Could not check your session. <v-btn @click="session.refresh">Try again</v-btn>
        </v-alert>
        <SignIn v-else-if="!session.user" />
        <template v-else>
          <v-alert v-if="session.signOutError" type="error" class="mb-4">
            Sign out failed. <v-btn @click="session.signOut">Retry</v-btn>
          </v-alert>
          <router-view v-if="permitted" :key="session.user.user_id + route.path" />
          <v-card v-else class="pa-6">
            <h1>Access unavailable</h1>
            <p class="my-4">Your account does not have access to this page.</p>
            <v-btn v-if="links.length" color="primary" :to="links[0].to">{{ links[0].title }}</v-btn>
            <p v-else>Contact your club administrator to check your permissions.</p>
          </v-card>
        </template>
      </v-container>
    </v-main>
  </v-app>
</template>
