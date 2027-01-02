import type { Trip } from './domain.ts'

export const eventPath = '/tm2/events/admin'
export interface Choice { id: number; name: string }
export interface BookingPolicy {
  open_days: number | null
  close_days: number
  cutoff_days: number
  cancellation_penalty_bps: number
  version: number
}
export interface AdminChoices {
  booking_policy: BookingPolicy
  trip_types?: Choice[]
  leaders: Choice[]
  committees: Choice[]
  questionnaires: Choice[]
  products: (Choice & { variants: Choice[] })[]
}
export interface Reservation extends Choice {
  required_per_participant: boolean
  reserved_dates: number
}
export const timeFields = {
  starts_at: 'Trip start',
  ends_at: 'Trip finish',
  booking_opens_at: 'Bookings open',
  booking_closes_at: 'Bookings close',
  cancellation_cutoff_at: 'Cancellation cutoff',
}
type TimeField = keyof typeof timeFields
type Times = Record<TimeField, string>
export interface AdminEvent extends Trip, Omit<Times,'booking_opens_at'> {
  booking_opens_at: string | null
  leader_user_id: number | null
  planning_group_id?: number | null
  capacity?: number | null
  has_bookings?: boolean
  advertised?: boolean
  location?: string
  trip_type_id?: number | null
  committee_group_id: number
  response_retention_months: number
  cancellation_penalty_bps: number
  state: string
  version: number
  questionnaire_revision_id: number | null
}

export function basisPoints(input: string) {
  const value = input.trim()
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(value)) throw Error('Use a penalty from 0 to 100 with up to two decimal places.')
  const [whole, fraction = ''] = value.split('.')
  const points = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  if (points > 10000) throw Error('The cancellation penalty cannot exceed 100%.')
  return points
}

export function penaltyError(input: string) {
  try {
    basisPoints(input)
    return ''
  } catch (error) {
    return (error as Error).message
  }
}

// Probe both sides of a daylight-saving change, then round-trip each possible
// offset. A skipped wall time has no matching instant, a repeated one has two.
export function occurrences(wall: string, zone: string) {
  if (!wall || !zone) return []
  const base = Date.parse(wall + ':00Z')
  if (!Number.isFinite(base) || new Date(base).toISOString().slice(0, 16) !== wall) return []
  const format = new Intl.DateTimeFormat('en-GB', { timeZone: zone, year: 'numeric',
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
  function asLocal(ms: number) {
    const parts = Object.fromEntries(format.formatToParts(ms).map(p => [p.type, p.value]))
    return Date.UTC(+parts.year, +parts.month - 1, +parts.day, +parts.hour, +parts.minute)
  }
  const offsets = new Set([base - 86400000, base, base + 86400000].map(ms => asLocal(ms) - ms))
  return [...offsets].filter(offset => asLocal(base - offset) === base).map(offset => {
    const minutes = Math.abs(offset / 60000)
    const sign = offset < 0 ? '-' : '+'
    const suffix = sign + String(Math.floor(minutes / 60)).padStart(2, '0') + ':' + String(minutes % 60).padStart(2, '0')
    return { title: 'UTC' + suffix, value: wall + ':00' + suffix, instant: base - offset }
  }).sort((a, b) => a.instant - b.instant)
}

export function schedule(times: Times, zone: string, selections: Partial<Times>, onPublish = false) {
  const result = { ...times }
  for (const key of Object.keys(timeFields) as TimeField[]) {
    if (onPublish && key==='booking_opens_at') continue
    const options = occurrences(times[key], zone)
    if (!options.length) throw Error(timeFields[key] + ' is not a valid time in ' + zone + '.')
    const choice = options.length === 1 ? options[0] : options.find(o => o.value === selections[key])
    if (!choice) throw Error('Choose a UTC offset for ' + timeFields[key].toLowerCase() + '.')
    result[key] = choice.value
  }
  const start = Date.parse(result.starts_at)
  if (Date.parse(result.ends_at) <= start) throw Error('Trip finish must be after the start.')
  if (!onPublish && Date.parse(result.booking_opens_at) >= Date.parse(result.booking_closes_at)) {
    throw Error('Bookings must open before they close.')
  }
  if (Date.parse(result.booking_closes_at) > start || Date.parse(result.cancellation_cutoff_at) > start) {
    throw Error('Bookings and the cancellation cutoff must be on or before the trip start.')
  }
  return result
}

export function publicationIssues(event: AdminEvent, products: Reservation[], choices: AdminChoices,
  revision: number | null, now: number) {
  const issues: string[] = []
  if (event.state !== 'draft' || !Number.isSafeInteger(event.version) || event.version < 1) {
    issues.push('Reload the current draft.')
  }
  if (!event.location?.trim() || !event.trip_type_id) issues.push('Set a location and trip type in Edit trip.')
  if (!choices.leaders.some(l => l.id === event.leader_user_id)) issues.push('Assign an eligible named leader before publication.')
  if (!(Date.parse(event.booking_closes_at) > now)) issues.push('The booking window has closed.')
  if (!products.some(p => p.required_per_participant && p.reserved_dates > 0)) {
    issues.push('Reserve a dated product required for each participant.')
  }
  if (!choices.questionnaires.some(q => q.id === revision)) issues.push('Select a questionnaire revision.')
  return issues
}
