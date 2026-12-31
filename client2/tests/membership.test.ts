import { test } from 'node:test'
import assert from 'node:assert/strict'
import { cents, checkoutKind, quote, shiftDay } from '../src/membership.ts'

test('last day of cover maps to an exclusive boundary across DST and leap years', () => {
  assert.equal(shiftDay('2028-02-29',1),'2028-03-01')
  assert.equal(shiftDay('2026-09-28',-1),'2026-09-27')
  assert.equal(shiftDay('2027-01-01',-1),'2026-12-31')
})
test('exact fees select free, deposit or card checkout', () => {
  assert.equal(cents('1.1'),110)
  assert.equal(cents('10.01'),1001)
  for (const value of ['', '-1', '0.499', '1e2','0x15']) assert.equal(cents(value), null)
  assert.equal(checkoutKind(0),'free')
  assert.equal(checkoutKind(1),'manual')
  assert.equal(checkoutKind(49),'manual')
  assert.equal(checkoutKind(50),'card')
})
test('checkout submits only the displayed quote, without owner or eligibility fields', () => {
  const expected = { cycle_id: 2, variant_id: 1, starts_on:'2026-05-01', ends_on:'2026-11-01', amount_minor:7, currency:'NZD' }
  assert.deepEqual(quote({ ...expected, full_price_minor:14, product_name:'Annual', variant_name:'Adult' }),expected)
})
