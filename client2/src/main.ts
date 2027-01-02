import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import { VueQueryPlugin, QueryClient } from '@tanstack/vue-query'
import { createVuetify } from 'vuetify'
import { aliases, md } from 'vuetify/iconsets/md'
import {
  VAlert, VApp, VAppBar, VAppBarNavIcon, VAutocomplete, VAvatar, VBtn, VCard, VCheckbox, VChip,
  VContainer, VDivider, VIcon, VList, VListItem, VMain, VMenu, VNavigationDrawer,
  VPagination, VProgressCircular, VSelect, VTextField, VTextarea, VSpacer,
} from 'vuetify/components'
import '@material-design-icons/font/filled.css'
import 'vuetify/styles'
import './style.css'
import App from './App.vue'
import { membershipAreas } from './membership'
import Trips from './Trips.vue'

// The opener verifies the session independently after Google returns.
if (window.opener && new URLSearchParams(location.search).has('oauth-login')) window.close()

const theme = getComputedStyle(document.documentElement)
const color = (key: string, fallback: string) => theme.getPropertyValue('--tm-' + key).trim() || fallback
const vuetify = createVuetify({
  components: {
    VAlert, VApp, VAppBar, VAppBarNavIcon, VAutocomplete, VAvatar, VBtn, VCard, VCheckbox, VChip,
    VContainer, VDivider, VIcon, VList, VListItem, VMain, VMenu, VNavigationDrawer,
    VPagination, VProgressCircular, VSelect, VTextField, VTextarea, VSpacer,
  },
  icons: { defaultSet: 'md', aliases, sets: { md } },
  defaults: {
    VBtn: { rounded: 'xl', elevation: 0, height: 44 },
    VCard: { rounded: 'xl', elevation: 0 },
    VTextField: { variant: 'outlined', density: 'comfortable', hideDetails: 'auto' },
    VSelect: { variant: 'outlined', density: 'comfortable', hideDetails: 'auto' },
  },
  theme: {
    themes: { light: { colors: {
      success: '#176339',
      primary: color('primary', '#096b60'),
      background: color('bg', '#f3f7f6'),
      surface: color('surface', '#ffffff'),
      'on-background': color('text', '#172f32'),
      'on-surface': color('text', '#172f32'),
    } } },
  },
})

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  scrollBehavior: () => ({ top: 0 }),
  routes: [
    { path: '/', redirect: '/trips' },
    { path: '/trips', component: Trips, meta: { access: 'member' } },
    { path: '/trips/:id(\\d+)', component: Trips, meta: { access: 'member' } },
    { path: '/trip-updates', component: () => import('./TripUpdates.vue'), meta: { access: 'member' } },
    { path: '/bookings', component: () => import('./Bookings.vue'), meta: { access: 'member' } },
    { path: '/profile', component: () => import('./Profile.vue'), meta: { access: 'profile' } },
    { path: '/system', component: () => import('./System.vue'), meta: { access: 'system' } },
    { path: '/system/users', component: () => import('./Users.vue'), meta: { access: 'system', tool: 'users' } },
    { path: '/system/groups', component: () => import('./Records.vue'), meta: { access: 'system', tool: 'groups' } },
    { path: '/system/lists', component: () => import('./Records.vue'), meta: { access: 'system', tool: 'lists' } },
    { path: '/system/appearance', component: () => import('./Appearance.vue'), meta: { access: 'system', tool: 'appearance' } },
    { path: '/system/email', component: () => import('./Diagnostics.vue'), meta: { access: 'system', tool: 'email' } },
    { path: '/system/audit', component: () => import('./Audit.vue'), meta: { access: 'system', tool: 'audit' } },
    { path: '/system/operations', component: () => import('./Diagnostics.vue'), meta: { access: 'system', tool: 'operations' } },
    { path: '/history', component: () => import('./History.vue'), meta: { access: 'history' } },
    { path: '/hire', component: () => import('./Hire.vue'), meta: { access: 'member' } },
    { path: '/membership', component: () => import('./Membership.vue'), meta: { access: 'membership' } },
    { path: '/admin/memberships', component: () => import('./MembershipAdmin.vue'), meta: { access: 'memberships' } },
    ...membershipAreas.map(({path}) => ({
      path: '/admin/memberships/' + path, component: () => import('./MembershipAdmin.vue'), meta: { access: 'memberships', area: path },
    })),
    { path: '/admin/fees', component: () => import('./Fees.vue'), meta: { access: 'fees' } },
    { path: '/admin/events', component: Trips, meta: { access: 'admin' } },
    { path: '/admin/events/policy', component: () => import('./TripPolicy.vue'), meta: { access: 'admin' } },
    { path: '/admin/events/series', component: () => import('./CreateTrip.vue'), meta: { access: 'admin', action: 'series' } },
    { path: '/admin/events/import', component: () => import('./TripImport.vue'), meta: { access: 'admin' } },
    ...['edit','copy'].map(action => ({
      path: '/admin/events/:id(\\d+)/' + action, component: () => import('./CreateTrip.vue'), meta: { access: 'admin', action },
    })),
    { path: '/admin/events/new', component: () => import('./CreateTrip.vue'), meta: { access: 'admin' } },
    { path: '/admin/events/:id(\\d+)', component: () => import('./TripSetup.vue'), meta: { access: 'admin' } },
    { path: '/:pathMatch(.*)*', redirect: '/trips' },
  ],
})

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false, staleTime: 30000 } },
})
createApp(App).use(createPinia()).use(VueQueryPlugin, { queryClient })
  .use(router).use(vuetify).mount('#app')
