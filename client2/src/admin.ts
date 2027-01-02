import { onBeforeRouteLeave } from 'vue-router'
import { onUnmounted, ref } from 'vue'
import { ApiError } from './api'

export const catalogues = [
  { resource: 'userAccountStatus', label: 'Account statuses', fields: ['status', 'description'], fixed: true },
  { resource: 'userAgeGroups', label: 'Age groups', fields: ['age_group', 'age'] },
  { resource: 'userMemberStatus', label: 'Membership statuses', fields: ['status'] },
  { resource: 'bookingStatus', label: 'Booking statuses', fields: ['status'] },
  { resource: 'seasons', label: 'Seasons', fields: ['season'] },
  { resource: 'tripDifficulty', label: 'Trip grades', fields: ['level', 'level_short', 'description'] },
  { resource: 'tripStatus', label: 'Trip statuses', fields: ['status'] },
  { resource: 'tripType', label: 'Trip types', fields: ['type'] },
  { resource: 'securityResource', label: 'Resources', fields: ['name', 'description'] },
  { resource: 'securityAccessLevel', label: 'Access levels', fields: ['name', 'description'] },
  { resource: 'securityAccessScope', label: 'Access scopes', fields: ['name', 'description'] },
]

export const sections = [
  { path: 'users', title: 'Users', icon: 'people', resource: 'users', text: 'Manage accounts, activation and group memberships.' },
  { path: 'groups', title: 'Security groups', icon: 'admin_panel_settings', resource: 'securityGroup', text: 'Manage groups and their resource permissions.' },
  { path: 'lists', title: 'Configuration', icon: 'tune', resource: '', text: 'Review reference lists, resources and access scopes.' },
  { path: 'appearance', title: 'Appearance', icon: 'palette', resource: 'siteAppearance', text: 'Preview club colours, typography and artwork.' },
  { path: 'email', title: 'Email settings', icon: 'mail', resource: 'gmailcert', text: 'Check delivery configuration and reconnect Gmail.' },
  { path: 'audit', title: 'Security audit', icon: 'history', resource: 'securityAudit', text: 'Review account, membership and permission changes.' },
  { path: 'operations', title: 'System health', icon: 'monitor_heart', resource: 'operations', text: 'Check operational alerts and outstanding work.' },
]
export function failure(e: unknown) {
  if (e instanceof ApiError) {
    if (e.code === 'stale_record' || e.code === 'stale_appearance') return 'This record changed. Your edits are still here. Reload to review the latest version.'
    if (e.status === 403) return 'You no longer have permission for this action.'
    if (e.code?.includes('username')) return 'This username is unavailable. Choose a different username.'
    if (e.code === 'change_reason_required') return 'Enter a reason for the account change.'
    if (e.code === 'invalid_profile') return 'Check your profile details. Enter a full name, a valid email address and a date of birth between 1 January 1900 and today.'
    if (e.code === 'built_in_group') return 'Built-in security groups cannot be deleted.'
    if (e.code === 'group_in_use') return 'Remove or reassign all linked memberships and grants first.'
    if (e.code === 'security_admin_required') return 'At least one active account must retain security administration permissions.'
    if (e.code === 'invalid_security_change') return 'The selected resource, method and scope cannot be granted together.'
    if (e.code === 'approval_email_unavailable') return 'The account must be active and have a valid email address.'
    if (e.code === 'age_range_overlap') return 'This age range overlaps another group.'
    if (e.code === 'invalid_age_range') return 'Use a non-empty age range starting at zero or older.'
    if (e.code === 'membership_cycle_overlap') return 'These dates overlap an existing cycle. Refresh the cycle list.'
    if (e.code === 'payment_reference_used') return 'This bank reference is already recorded. Check the statement before trying again.'
    if (e.code === 'duplicate_catalogue_choice') return 'Check the stock code and age group assignments for duplicates.'
    if (e.code === 'offer_unavailable') return 'This quote is no longer available. Refresh membership to see the current offers.'
    if (e.code === 'payment_unavailable') return 'Payment is unavailable. Refresh and check the payment status before retrying.'
    if (e.code === 'membership_approval_required') return 'This cycle still needs approval. Refresh your membership to check its status.'
    if (e.status === 409) return 'This change conflicts with existing records. Check for duplicates or linked records.'
    if (e.status === 429) return 'Please wait before trying again.'
    if (e.status === 400 || e.status === 422) return 'Check the values and try again.'
  }
  return 'Could not complete the request. Refresh the record before retrying.'
}

export function useEditor() {
  const busy = ref(false)
  const error = ref('')
  const notice = ref('')
  const dirty = ref(false)
  const discard = () => !busy.value && (!dirty.value || window.confirm('Discard unsaved changes?'))
  onBeforeRouteLeave(discard)
  function unload(event: BeforeUnloadEvent) {
    if (dirty.value || busy.value) event.preventDefault()
  }
  window.addEventListener('beforeunload', unload)
  onUnmounted(() => window.removeEventListener('beforeunload', unload))
  async function run(action: () => Promise<void>, success = '') {
    if (busy.value) return
    busy.value = true
    error.value = notice.value = ''
    try {
      await action()
      if (success) notice.value = success
    } catch (e) {
      error.value = failure(e)
    } finally { busy.value = false }
  }
  return { run, busy, dirty, error, notice, discard }
}

export interface Choice { id: number; name: string }
export interface Age { id: number; age_group: string }
export function byName(a: Choice, b: Choice) {
  return a.name.localeCompare(b.name, 'en-NZ', { sensitivity: 'base' }) || a.id - b.id
}
export function byAge(a: Age, b: Age) { return a.age_group.localeCompare(b.age_group, 'en-NZ', { sensitivity: 'base' }) }
