export interface Member { user_id: number; name: string }
export interface Grant {
  user_id: number
  resource: string
  access_level: string
  access_scope: string
}

export function permits(grants: Grant[], resource: string, method: string, scope: 'own' | 'any') {
  return grants.some(g =>
    g.resource.toLowerCase() === resource.toLowerCase() &&
    g.access_level.toUpperCase() === method &&
    ['any', scope].includes(g.access_scope.toLowerCase()))
}

export function apiPrefix(base?: string) {
  if (!base || !/^\/(?!\/)[\w./-]*$/.test(base) || base.split('/').includes('..')) {
    throw Error('The server configuration is unavailable.')
  }
  return base.replace(/\/$/, '')
}

export interface Trip {
  id: number
  name: string
  description: string
  starts_at: string
  ends_at: string
  time_zone: string
}

export function dateAt(instant: string, zone: string) {
  return new Intl.DateTimeFormat('sv-SE', {
    timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit',
  }).format(new Date(instant))
}

export interface AgeBand { age_group: string; age?: string | null }

// PostgreSQL returns each int4range with an inclusive start and exclusive end.
// This previews the group only. The API prices each service on its own date.
export function ageGroupOn(birth: string, day: string, bands: AgeBand[]) {
  if (!birth || birth > day || birth < '1900-01-01') return
  const years = Number(day.slice(0, 4)) - Number(birth.slice(0, 4)) - Number(day.slice(5) < birth.slice(5))
  return bands.find(band => {
    const range = /^\[(\d+),(\d*)\)$/.exec(band.age ?? '')
    return range && years >= Number(range[1]) && (!range[2] || years < Number(range[2]))
  })?.age_group
}

export function dateLabel(date: string) {
  return new Intl.DateTimeFormat('en-NZ', {
    timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric',
  }).format(new Date(date))
}

export function dateRange(start: string, end: string) {
  return start === end ? dateLabel(start) : dateLabel(start) + ' – ' + dateLabel(end)
}

export function tripDates(t: Trip) {
  return dateRange(dateAt(t.starts_at, t.time_zone), dateAt(t.ends_at, t.time_zone))
}

export function matchTrip(t: Trip, search: string, month: string) {
  return (t.name + ' ' + t.description).toLowerCase().includes(search.trim().toLowerCase()) &&
    (!month || (dateAt(t.starts_at, t.time_zone).slice(0, 7) <= month &&
      dateAt(t.ends_at, t.time_zone).slice(0, 7) >= month))
}

export function money(minor: number, currency: string) {
  if (!Number.isSafeInteger(minor) || minor < 0 || currency !== 'NZD') return 'Price unavailable'
  return 'NZ$' + Math.floor(minor / 100).toLocaleString('en-NZ') + '.' + String(minor % 100).padStart(2, '0')
}
