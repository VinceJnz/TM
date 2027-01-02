import assert from 'node:assert/strict'
import test from 'node:test'
import { ageGroupOn, apiPrefix, permits, dateAt, matchTrip, money } from '../src/domain.ts'
import { collectAnswers, nextDate, selectChoices } from '../src/booking.ts'

test('age group preview follows configured birthdays, gaps and unbounded ranges', () => {
  const bands = [
    {age_group:'Life', age:null}, {age_group:'Junior', age:'[0,18)'},
    {age_group:'Open', age:'[18,60)'}, {age_group:'Senior', age:'[65,)'},
  ]
  assert.equal(ageGroupOn('2009-07-02','2027-07-01',bands), 'Junior')
  assert.equal(ageGroupOn('2009-07-02','2027-07-02',bands), 'Open')
  assert.equal(ageGroupOn('1962-07-02','2027-07-02',bands), 'Senior')
  assert.equal(ageGroupOn('1965-07-02','2027-07-02',bands), undefined)
  assert.equal(ageGroupOn('2008-02-29','2026-02-28',bands), 'Junior')
  assert.equal(ageGroupOn('2008-02-29','2026-03-01',bands), 'Open')
  assert.equal(ageGroupOn('','2027-07-02',bands), undefined)
  assert.equal(ageGroupOn('2030-01-01','2027-07-02',bands), undefined)
})

test('only a configured same-origin prefix is accepted', () => {
  assert.equal(apiPrefix('/custom/v9/'), '/custom/v9')
  for (const path of [undefined, '', '//invalid', '/\\host', 'https://invalid', '/../v1']) {
    assert.throws(() => apiPrefix(path))
  }
})

test('read, write and unrestricted access are separate', () => {
  const grants = [{ user_id: 1, resource: 'TM2Bookings', access_level: 'get', access_scope: 'own' }]
  assert.equal(permits(grants, 'tm2Bookings', 'GET', 'own'), true)
  assert.equal(permits(grants, 'tm2Bookings', 'POST', 'own'), false)
  assert.equal(permits(grants, 'tm2Bookings', 'GET', 'any'), false)
  assert.equal(permits(grants, 'tm2Events', 'GET', 'any'), false)
})

test('use event-local dates across a month boundary and calendar days during DST', () => {
  const t = { id: 1, name: 'Alpine', description: 'Winter', time_zone: 'Pacific/Auckland',
    starts_at: '2027-01-30T21:00:00Z', ends_at: '2027-01-31T21:00:00Z' }
  assert.equal(dateAt(t.starts_at, t.time_zone), '2027-01-31')
  assert.equal(matchTrip(t, 'alp', '2027-01'), true)
  assert.equal(matchTrip(t, 'WINTER', '2027-02'), true)
  assert.equal(matchTrip(t, '', '2027-03'), false)
  assert.equal(nextDate('2027-09-26'), '2027-09-27')
})

test('required no answers survive, empty optional fields are omitted', () => {
  const q = [{ key: 'first', label: 'Question', type: 'yes_no' as const, required: true },
    { key: 'second', label: 'Other', type: 'text' as const, required: false }]
  assert.deepEqual(collectAnswers(q, { first: false, second: '', old: 'discard' }), { first: false })
  assert.throws(() => collectAnswers(q, {}))
})

test('rates are selected from current offers and zero prices remain valid', () => {
  const offers = [{ id: 7, product_id: 2, product_name: 'Hire', variant_name: 'Adult',
    price_minor: 0, currency: 'NZD', charge_unit: 'day', required_per_participant: true }]
  assert.throws(() => selectChoices(offers, {}))
  assert.throws(() => selectChoices(offers, { 2: 8 }))
  assert.deepEqual(selectChoices(offers, { 2: 7 }), [{ variant_id: 7, price_minor: 0 }])
  assert.equal(money(1205, 'NZD'), 'NZ$12.05')
  assert.equal(money(5, 'NZD'), 'NZ$0.05')
})
