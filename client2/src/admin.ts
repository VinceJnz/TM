import { Resources } from './resources.ts'
import { onBeforeRouteLeave } from 'vue-router'
import { onUnmounted, ref } from 'vue'
import { ApiError } from './api'

export const catalogues = [
  { resource: Resources.userAccountStatus, label: 'Account statuses', fields: ['status', 'description'], fixed: true },
  { resource: Resources.userAgeGroups, label: 'Age groups', fields: ['age_group', 'age'] },
  { resource: Resources.userMemberStatus, label: 'Membership statuses', fields: ['status'] },
  { resource: Resources.bookingStatus, label: 'Booking statuses', fields: ['status'] },
  { resource: Resources.seasons, label: 'Seasons', fields: ['season'] },
  { resource: Resources.tripDifficulty, label: 'Trip grades', fields: ['level', 'level_short', 'description'] },
  { resource: Resources.tripStatus, label: 'Trip statuses', fields: ['status'] },
  { resource: Resources.tripType, label: 'Trip types', fields: ['type'] },
  { resource: Resources.securityResource, label: 'Resources', fields: ['name', 'description'] },
  { resource: Resources.securityAccessLevel, label: 'Access levels', fields: ['name', 'description'] },
  { resource: Resources.securityAccessScope, label: 'Access scopes', fields: ['name', 'description'] },
]

export const sections = [
  { path: 'users', title: 'Users', icon: 'people', resource: Resources.users, text: 'Manage accounts, activation and group memberships.' },
  { path: 'groups', title: 'Security groups', icon: 'admin_panel_settings', resource: Resources.securityGroup, text: 'Manage groups and their resource permissions.' },
  { path: 'lists', title: 'Configuration', icon: 'tune', resource: '', text: 'Review reference lists, resources and access scopes.' },
  { path: 'appearance', title: 'Appearance', icon: 'palette', resource: Resources.siteAppearance, text: 'Preview club colours, typography and artwork.' },
  { path: 'email', title: 'Email settings', icon: 'mail', resource: Resources.gmailcert, text: 'Check delivery configuration and reconnect Gmail.' },
  { path: 'audit', title: 'Security audit', icon: 'history', resource: Resources.securityAudit, text: 'Review account, membership and permission changes.' },
  { path: 'operations', title: 'System health', icon: 'monitor_heart', resource: Resources.operations, text: 'Check operational alerts and outstanding work.' },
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
    if (e.code === 'security_admin_required') return 'At least one active account must retain security administration permissions. Keep an active SysAdmin.'
    if (e.code === 'required_sysadmin_grant') return 'This permission is required for system administration. SysAdmin must keep it.'
    if (e.code === 'protected_permission_key') return 'This reference is managed by the application. You can change its display name.'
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
export function byName(a: Choice, b: Choice) {
  return a.name.localeCompare(b.name, 'en-NZ', { sensitivity: 'base' }) || a.id - b.id
}
