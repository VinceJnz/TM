import { Resources } from './resources.ts'
import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { useQueryClient } from '@tanstack/vue-query'
import { ApiError, json, request } from './api'
import { sections as tools, catalogues } from './admin'
import { membershipAreas } from './membership'
import { permits, type Grant, type Member } from './domain'

export const useSession = defineStore('session', () => {
  const cache = useQueryClient()
  const user = ref<Member | null>(null)
  const grants = ref<Grant[]>([])
  const state = ref<'loading' | 'guest' | 'ready' | 'failed'>('loading')
  const signingOut = ref(false)
  const signOutError = ref(false)
  let current: AbortController | undefined
  const can = (resource: string, method = 'GET', scope: 'own' | 'any' = 'any') =>
    permits(grants.value, resource, method, scope)
  const lists = computed(() => catalogues.filter(item => can(item.resource)))
  const sections = computed(() => tools.filter(item => item.resource ? can(item.resource) : lists.value.length > 0))
  const membership = computed(() => can(Resources.tm2MembershipOffers,'GET','own'))
  const membershipTools = computed(() => membershipAreas.filter(area => can(area.resource)))
  const profile = computed(() => can(Resources.myProfile, 'GET', 'own'))
  const memberAccess = computed(() => permits(grants.value, Resources.tm2Bookings, 'GET', 'own'))
  const canBook = computed(() => permits(grants.value, Resources.tm2Bookings, 'POST', 'own'))
  const adminAccess = computed(() => permits(grants.value, Resources.tm2Events, 'GET', 'any'))
  const catalogueAccess = computed(() => permits(grants.value, Resources.tm2Catalogue, 'GET', 'any'))
  const tripFeeAccess = computed(() => permits(grants.value, Resources.tripCosts, 'GET', 'any') &&
    permits(grants.value, Resources.tripCostGroups, 'GET', 'any'))
  const feeAccess = computed(() => catalogueAccess.value || tripFeeAccess.value)
  const ownRoster = computed(() => permits(grants.value, Resources.bookingPeople, 'GET', 'own'))
  const anyRoster = computed(() => permits(grants.value, Resources.bookingPeople, 'GET', 'any'))
  const historySources = [
    { resource: Resources.myBookings, label: 'My bookings', scope: 'own' },
    { resource: Resources.trips, label: 'Trips', scope: 'any' },
    { resource: Resources.bookings, label: 'All bookings', scope: 'any' },
    { resource: Resources.payments, label: 'Payments', scope: 'any' },
    { resource: Resources.refunds, label: 'Refunds', scope: 'any' },
  ] as const
  const historyAccess = computed(() => historySources.filter(source =>
    permits(grants.value, source.resource, 'GET', source.scope)))
  const canManageTrips = computed(() => adminAccess.value && permits(grants.value, Resources.tm2Events, 'POST', 'any'))
  const channel = typeof BroadcastChannel !== 'undefined' ? new BroadcastChannel('tm-session') : null

  function clear(next: 'guest' | 'failed' | 'loading') {
    current?.abort()
    cache.clear()
    user.value = null
    grants.value = []
    state.value = next
    signOutError.value = false
  }

  async function refresh() {
    if (signingOut.value) return
    current?.abort()
    const controller = new AbortController()
    current = controller
    const signal = controller.signal
    try {
      const status = await json<{ authenticated: boolean; user: Member | null }>('/auth/status', signal)
      if (signal.aborted) return
      if (!status.authenticated) return clear('guest')
      const account = status.user
      if (!account || !Number.isSafeInteger(account.user_id) || account.user_id <= 0) throw Error()
      if (user.value && user.value.user_id !== account.user_id) {
        cache.clear()
        user.value = null
        grants.value = []
        state.value = 'loading'
      }
      const items = await json<Grant[]>('/auth/menuList/', signal)
      if (signal.aborted) return
      if (!Array.isArray(items) || items.some(g => g.user_id !== account.user_id)) throw Error()
      if (JSON.stringify(grants.value) !== JSON.stringify(items)) cache.clear()
      user.value = account
      grants.value = items
      state.value = 'ready'
    } catch (error) {
      if (!signal.aborted) clear(error instanceof ApiError && error.status === 401 ? 'guest' : 'failed')
    }
  }

  async function signOut() {
    signingOut.value = true
    signOutError.value = false
    current?.abort()
    try {
      await request('/auth/logout/', undefined, {})
      clear('guest')
      channel?.postMessage('signed-out')
    } catch {
      signOutError.value = !!user.value
    } finally {
      signingOut.value = false
    }
  }

  async function signedIn() {
    await refresh()
    if (user.value) channel?.postMessage('signed-in')
  }

  window.addEventListener('tm-session-expired', () => clear('guest'))
  window.addEventListener('pageshow', event => { if (event.persisted) void refresh() })
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && user.value) void refresh()
  })
  if (channel) channel.onmessage = () => { clear('loading'); void refresh() }
  return { user, state, can, lists, sections, membership, membershipTools, profile, ownRoster, anyRoster, historyAccess, catalogueAccess, tripFeeAccess, feeAccess, memberAccess, canBook, adminAccess, canManageTrips, signOutError, signingOut, refresh, signOut, signedIn }
})
