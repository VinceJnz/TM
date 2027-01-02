import assert from 'node:assert/strict'
import test from 'node:test'
import { basisPoints, occurrences, publicationIssues, schedule } from '../src/tripAdmin.ts'

const zone = 'Pacific/Auckland'
const times = {
  starts_at: '2027-04-04T02:30', ends_at: '2027-04-11T15:00',
  booking_opens_at: '2027-03-01T09:00', booking_closes_at: '2027-04-03T12:00',
  cancellation_cutoff_at: '2027-04-02T12:00',
}

test('require explicit offset when a time repeats and reject skipped clock times', () => {
  const choices = occurrences(times.starts_at, zone)
  assert.deepEqual(choices.map(c => c.title), ['UTC+13:00', 'UTC+12:00'])
  assert.throws(() => schedule(times, zone, {}), /offset/)
  assert.throws(() => schedule(times, zone, { starts_at: '2027-04-04T02:30:00-04:00' }), /offset/)
  const result = schedule(times, zone, { starts_at: choices[0].value })
  assert.equal(result.starts_at, '2027-04-04T02:30:00+13:00')
  assert.equal(result.ends_at, '2027-04-11T15:00:00+12:00')
  assert.equal(occurrences('2027-09-26T02:30', zone).length, 0)
  assert.equal(occurrences('2027-02-29T07:00', zone).length, 0)
  assert.equal(occurrences('2027-09-26T12:30', 'Pacific/Chatham')[0].title, 'UTC+13:45')
})

test('validate schedule ordering using instants, preserving the selected wall times', () => {
  const day = { ...times, starts_at: '2027-04-04T02:45', ends_at: '2027-04-04T02:15' }
  const offsets = { starts_at: '2027-04-04T02:45:00+13:00', ends_at: '2027-04-04T02:15:00+12:00' }
  assert.equal(schedule(day, zone, offsets).ends_at, offsets.ends_at)
  assert.throws(() => schedule({ ...day, ends_at: '2027-04-03T10:00' }, zone, offsets), /finish/)
  assert.throws(() => schedule({ ...day, booking_closes_at: '2027-04-04T04:00' }, zone, offsets), /start/)
  assert.throws(() => schedule({ ...day, booking_opens_at: times.booking_closes_at }, zone, offsets), /open/)
  assert.throws(() => schedule({ ...day, cancellation_cutoff_at: '2027-04-05T10:00' }, zone, offsets), /cutoff/)
})

test('convert penalty percentages to exact basis points', () => {
  assert.equal(basisPoints('0'), 0)
  assert.equal(basisPoints('12.35'), 1235)
  assert.equal(basisPoints('0.03'), 3)
  assert.equal(basisPoints('100.00'), 10000)
  for (const v of ['-1', '', '1e1', '100.01', '12.345']) assert.throws(() => basisPoints(v))
})

test('a draft needs a leader, booking window, dated required product, version and questionnaire', () => {
  const t = { ...times, id: 3, location:'Mountain hut',trip_type_id:1, name: 'Trip', description: '', time_zone: zone, state: 'draft',
    leader_user_id: 5, committee_group_id: 1, response_retention_months: 6,
    cancellation_penalty_bps: 0, version: 2, questionnaire_revision_id: null,
    booking_closes_at: '2027-04-03T12:00:00+13:00' }
  const before = Date.parse(t.booking_closes_at) - 1
  const options = { leaders: [{ id: 5, name: 'Leader' }], questionnaires: [{ id: 9, name: 'Revision' }],
    committees: [], products: [] }
  const product = { id: 1, name: 'Hut', required_per_participant: true, reserved_dates: 7 }
  assert.deepEqual(publicationIssues(t, [product], options, 9, before), [])
  for (const change of [{ version: 0 }, { state: 'published' }, { leader_user_id: 404 }]) {
    assert.equal(publicationIssues({ ...t, ...change }, [product], options, 9, before).length, 1)
  }
  assert.equal(publicationIssues(t, [{ ...product, required_per_participant: false }], options, 9, before).length, 1)
  assert.equal(publicationIssues(t, [{ ...product, reserved_dates: 0 }], options, 9, before).length, 1)
  assert.equal(publicationIssues(t, [], options, null, before + 1).length, 3)
})
