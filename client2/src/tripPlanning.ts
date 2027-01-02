import { dateAt, dateRange } from './domain.ts'
import { shiftDay } from './membership.ts'
import { occurrences, schedule, timeFields, type AdminEvent } from './tripAdmin.ts'

export type Draft = Omit<AdminEvent,'id'|'version'|'state'|'questionnaire_revision_id'|'has_bookings'|'advertised'>
type TimeKey = keyof typeof timeFields
export const timeKeys = Object.keys(timeFields) as TimeKey[]
export type Candidate = { row: number; name: string; start: string; draft?: Draft; error?: string }
export const maxBatch = 100
export const maxBytes = 1024 * 1024

export function stateLabel(t: {state?: string; ends_at: string; advertised?: boolean}) {
  if (t.advertised) return 'advertised'
  return t.state === 'published' && Date.parse(t.ends_at) <= Date.now() ? 'completed' : t.state
}
export function wallTime(value: string, zone: string) {
  const date = dateAt(value,zone)
  const time = new Intl.DateTimeFormat('en-GB',{timeZone:zone,hour:'2-digit',minute:'2-digit',hourCycle:'h23'})
    .format(new Date(value))
  return date + 'T' + time
}

// Calendar days before departure in the trip's own time zone.
export const bookingPolicy = {
  booking_opens_at: 'open_days',
  booking_closes_at: 'close_days',
  cancellation_cutoff_at: 'cutoff_days',
} as const
export type BookingKey = keyof typeof bookingPolicy
export const bookingKeys = Object.keys(bookingPolicy) as BookingKey[]
export function bookingDefault(start: string, days: number | null) {
  if (days === null || !/^\d{4}-\d\d-\d\dT\d\d:\d\d$/.test(start) || !Number.isFinite(Date.parse(start+'Z'))) return ''
  return shiftDay(start.slice(0,10),-days) + start.slice(10)
}

export function departures(start: string, interval: number, limit: number | string, monthly = false) {
  const validDate = (day:string) => /^\d{4}-\d\d-\d\d$/.test(day) && Number.isFinite(Date.parse(day)) && shiftDay(day,0) === day
  if (!validDate(start)) throw Error('Enter the first departure.')
  if (!Number.isInteger(interval) || interval < 1 || interval > 52) throw Error('Choose an interval from 1 to 52.')
  if (typeof limit === 'string') {
    if (!validDate(limit) || limit < start) throw Error('Choose an end date on or after the first departure.')
  } else if (!Number.isInteger(limit) || limit < 1 || limit > maxBatch) throw Error('Enter 1 to 100 trips, including the first.')
  const dates: string[] = []
  for (let i=0; typeof limit === 'string' || i<limit; i++) {
    const target = new Date(start)
    if (monthly) target.setUTCMonth(target.getUTCMonth()+i*interval,1)
    else target.setUTCDate(target.getUTCDate()+i*interval*7)
    if (target.getUTCFullYear()>9999) {
      if (typeof limit === 'string') break
      throw Error('The last departure is beyond the supported calendar.')
    }
    const day = monthly ? target.toISOString().slice(0,8)+start.slice(-2) : target.toISOString().slice(0,10)
    if (typeof limit === 'string' && day>limit) break
    if (dates.length >= maxBatch) throw Error('Preview up to 100 trips at a time. Shorten the series.')
    dates.push(day)
  }
  return dates
}

// Move wall times by calendar days, including dates on the far side of a DST transition.
export function series(first: Draft, interval: number, limit: number | string, monthly = false): Candidate[] {
  const local = Object.fromEntries(timeKeys.map(k => [k,first[k] === null ? '' : wallTime(first[k],first.time_zone)])) as Record<TimeKey,string>
  const start = local.starts_at.slice(0,10)
  const rows: Candidate[] = []
  const base = Date.parse(start)
  for (const day of departures(start,interval,limit,monthly)) {
    const item: Candidate = {row:rows.length+1,name:first.name,start:day}
    try {
      if (shiftDay(day,0) !== day) throw Error('This month has no such day. Choose another date separately.')
      const times = {...local}
      const days = (Date.parse(day) - base) / 86400000
      for (const key of timeKeys) if (local[key]) times[key] = shiftDay(local[key].slice(0,10),days) + local[key].slice(10)
      const onPublish = first.booking_opens_at === null
      const instants = rows.length ? schedule(times,first.time_zone,{},onPublish) : first
      item.draft = {...first,...instants,booking_opens_at:onPublish ? null : instants.booking_opens_at}
    } catch (e) { item.error = e instanceof Error ? e.message : 'Check the schedule.' }
    rows.push(item)
  }
  return rows
}

// CSV wall times without an offset are already local to the trip.
export function previewDates(row: Draft) {
  const calendarDate = (input:string) => input.length === 16 ? input.slice(0,10) : dateAt(input,row.time_zone)
  return dateRange(calendarDate(row.starts_at),calendarDate(row.ends_at))
}

export function offsetFor(value: string, zone: string) {
  const instant = Math.floor(Date.parse(value)/60000)*60000
  return occurrences(wallTime(value,zone),zone).find(o => o.instant === instant)?.value
}

const columns = ['name','description','time_zone',...timeKeys,'location','trip_type_id','leader_user_id','planning_group_id','committee_group_id',
  'capacity','cancellation_penalty_bps','response_retention_months'] as const

function cell(value: string | number | null | undefined) {
  let text = String(value ?? '')
  // Protect spreadsheets against formulas. Escape literal leading apostrophes reversibly.
  if (/^(?:'|\s*[=+@-]|[\t\r\n])/.test(text)) text = "'" + text
  return '"' + text.replaceAll('"','""') + '"'
}
export function exportCSV(rows: Draft[]) {
  return '\uFEFF' + [['trip_format',...columns].join(','), ...rows.map(row =>
    ['1', ...columns.map(key => cell(key === 'booking_opens_at' && row[key] === null ? 'publication' : row[key]))].join(','))].join('\r\n') + '\r\n'
}

function records(text: string) {
  const rows: string[][] = []
  let row: string[] = []
  let value = ''
  let quoted = false
  let closed = false
  for (let i=0; i<=text.length; i++) {
    const c = text[i]
    if (quoted) {
      if (c === '"') {
        if (text[i+1] === '"') { value += '"'; i++ }
        else { quoted = false; closed = true }
      } else if (c === undefined) throw Error('An opening quote is missing its closing quote.')
      else value += c
    } else if (c === ',' || c === '\r' || c === '\n' || c === undefined) {
      if (c === ',' || value || row.length || closed) row.push(value)
      value = ''
      closed = false
      if (c !== ',') {
        if (c === '\r' && text[i+1] === '\n') i++
        if (row.length) rows.push(row)
        if (rows.length > maxBatch+1) throw Error('Import at most 100 trips per file.')
        row = []
      }
    } else if (closed || (c === '"' && value)) throw Error('Unexpected character near a quoted field.')
    else if (c === '"') quoted = true
    else value += c
  }
  return rows
}

export function importCSV(text: string): Candidate[] {
  if (new TextEncoder().encode(text).length > maxBytes) throw Error('Choose a CSV file under 1 MiB.')
  const [header,...rows] = records(text.replace(/^\uFEFF/,''))
  if (!header || header.length !== columns.length+1 || header.join(',') !== ['trip_format',...columns].join(',')) {
    throw Error('The header does not match the trip template. Download a fresh template.')
  }
  if (!rows.length) throw Error('The file contains no trips.')
  return rows.map((row,index) => {
    const item: Candidate = {row:index+2,name:row[1] ?? '',start:row[4] ?? ''}
    try {
      if (row.length !== header.length || row[0] !== '1') throw Error('Use format 1 and all template columns.')
      const fields = Object.fromEntries(columns.map((k,i) => [k,row[i+1].replace(/^'(?='|\s*[=+@-]|[\t\r\n])/,'')]))
      function integer(k: typeof columns[number]) {
        const value = fields[k]
        if (!/^\d+$/.test(value) || !Number.isSafeInteger(Number(value))) throw Error('Check ' + k + '.')
        return Number(value)
      }
      const optional = (key: typeof columns[number]) => fields[key] === '' ? null : integer(key)
      item.draft = {
        name: fields.name, description: fields.description, time_zone: fields.time_zone,
        location:fields.location,trip_type_id:optional('trip_type_id'),
        starts_at: fields.starts_at, ends_at: fields.ends_at, booking_opens_at: fields.booking_opens_at === 'publication' ? null : fields.booking_opens_at,
        booking_closes_at: fields.booking_closes_at, cancellation_cutoff_at: fields.cancellation_cutoff_at,
        leader_user_id: optional('leader_user_id'), planning_group_id: optional('planning_group_id'),
        committee_group_id: integer('committee_group_id'), capacity: optional('capacity'),
        cancellation_penalty_bps: integer('cancellation_penalty_bps'),
        response_retention_months: integer('response_retention_months'),
      }
    } catch (e) { item.error = e instanceof Error ? e.message : 'Invalid row.' }
    return item
  })
}
export function downloadCSV(rows: Draft[], filename: string) {
  const url = URL.createObjectURL(new Blob([exportCSV(rows)],{type:'text/csv;charset=utf-8'}))
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  setTimeout(() => URL.revokeObjectURL(url),1000)
}
