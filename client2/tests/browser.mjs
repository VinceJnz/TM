import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import { join } from 'node:path'
import { tmpdir } from 'node:os'

// All network requests are intercepted. Use only fictional data in this test.
import { checkRegistration, checkSystem, systemFixture } from './system.mjs'
import { checkPlanning } from './planning.mjs'
import { membershipFixture, checkMembership } from './membership.mjs'
const membership = membershipFixture()
const fixture = systemFixture()
const browser = await chromium.launch({ channel: process.env.BROWSER_CHANNEL || 'msedge' })
const context = await browser.newContext()
const origin = 'https://club.example.test'
const base = origin + '/client2/'
const root = process.env.CLIENT2_TEST_DIST || '../api-server/client2-dist/'
const trip = { id: 12, name: 'Travers Valley', description: 'A weekend in the national park.',
  starts_at: '2027-05-01T00:00:00Z', ends_at: '2027-05-02T04:00:00Z', time_zone: 'Pacific/Auckland' }
const offer = { id: 6, product_id: 7, product_name: 'Hut', variant_name: 'Adult', price_minor: 2500,
  currency: 'NZD', charge_unit: 'night', required_per_participant: true }
const user = { user_id: 51, name: 'Sam Example' }
let active = false
let admin = true
let historyReads = 0
let adminWrite = false
let eventDraft
const bookingPolicy = {open_days:null,close_days:5,cutoff_days:5,version:1,cancellation_penalty_bps:1850}
let reservations = []
let stale = true
let productConflict = true
let choicesUnavailable = true
let publishInput
let write = true
let expired = false
let draft
let hire
const faults = []
context.on('page', page => page.on('pageerror', e => faults.push(e.message)))
await context.route('**/*', async route => {
  const req = route.request()
  const url = new URL(req.url())
  const path = url.pathname
  const send = json => route.fulfill({ json })
  const script = body => route.fulfill({ contentType: 'application/javascript', body })
  if (url.origin !== origin) return route.abort()
  if (path.startsWith('/client2/')) {
    const file = path.startsWith('/client2/assets/') ? path.slice('/client2/'.length) : 'index.html'
    return route.fulfill({ path: join(root, file) })
  }
  if (path === '/site-icon') return route.fulfill({ status: 204 })
  if (path === '/client-config.js') return script('window.TM_CONFIG={apiBase:"/custom/v9/"}')
  if (path === '/site-brand.js') return script('window.TM_BRAND={name:"Alpine Club"}')
  if (path === '/site-theme.css') return route.fulfill({ contentType: 'text/css', body: ':root{--tm-primary:#096b60}' })
  const endpoint = path.replace(/^\/custom\/v9/, '')
  if (await membership.handle(route, endpoint) !== false) return
  if (await fixture.handle(route, endpoint, url) !== false) return
  if (endpoint === '/auth/status') return send({ authenticated: active, user: active ? user : null })
  if (endpoint === '/auth/login') return route.fulfill({ status: 202, body: 'OTP sent' })
  if (endpoint === '/auth/forgot-password') return route.fulfill({ status: 202 })
  if (endpoint === '/auth/reset-password') return route.fulfill({ status: 204 })
  if (endpoint === '/auth/login-password') {
    if (!req.postDataJSON().user_password) return route.fulfill({ status: 400 })
    return send({ status: 'otp_sent' })
  }
  if (endpoint === '/auth/verify-otp' || endpoint === '/auth/verify-password-otp') {
    if (!req.postDataJSON().token) return route.fulfill({ status: 400 })
    active = true
    return send({ status: 'logged_in' })
  }
  if (endpoint === '/auth/logout/') { active = false; return route.fulfill({ status: 202 }) }
  if (endpoint === '/auth/menuList/') return send([
    ...fixture.permissions(admin),
    ...membership.permissions(admin),
    ...['tm2Catalogue', 'tripCosts', 'tripCostGroups'].map(resource =>
      ({ user_id: 51, resource, access_scope: admin ? 'any' : 'own', access_level: 'GET' })),
    { user_id: 51, resource: 'trips', access_scope: admin ? 'any' : 'own', access_level: 'GET' },
    ...(write ? [{ user_id: 51, resource: 'bookingPeople', access_scope: admin ? 'any' : 'own', access_level: 'GET' }] : []),
    ...['payments', 'refunds'].map(resource => ({ user_id: 51, resource, access_scope: admin ? 'any' : 'own', access_level: 'GET' })),
    ...(admin ? [{ user_id: 51, resource: 'bookings', access_scope: 'any', access_level: 'GET' }] : []),
    ...(write ? [{ user_id: 51, resource: 'myBookings', access_scope: 'own', access_level: 'GET' }] : []),
    { user_id: 51, resource: 'tm2Bookings', access_scope: 'own', access_level: 'GET' },
    ...(write ? [{ user_id: 51, resource: 'tm2Bookings', access_scope: 'own', access_level: 'POST' }] : []),
    ...(admin ? [{ user_id: 51, resource: 'tm2Events', access_scope: 'any', access_level: 'GET' }] : []),
    ...(adminWrite ? [{ user_id: 51, resource: 'tm2Events', access_scope: 'any', access_level: 'POST' }] : []),
  ])
  if (expired) return route.fulfill({ status: 401 })
  if (endpoint === '/tripCostGroups') return send([{ id: 1, description: 'Winter weekends' }])
  if (endpoint === '/tripCosts') return send([{ id: 1, trip_cost_group_id: 1, member_status: 'Member',
    user_age_group: 'Adult', season: 'Winter', amount: 27.25 }])
  if (endpoint === '/tm2/catalogue/admin/choices') return send({ groups: [], age_groups: [{ id: 3, name: 'Adult' }] })
  if (endpoint === '/tm2/catalogue/admin') return send([{ id: 1, name: 'Club tents', state: 'published',
    stock_pools: [{ id: 1, name: 'Tents', quantity: 5 }], variants: [
      { id: 1, name: 'Two person', price_minor: 1050, currency: 'NZD', charge_unit: 'day',
        stock_code: 'TENT-2', stock_pool_id: 1, rates: [{ age_group_id: 3, is_member: true }] },
    ] }])
  if (endpoint === '/bookings/8/bookingPeople' || endpoint === '/payments/booking/8') return send([])
  if (endpoint === '/bookings/7/bookingPeople') {
    assert.equal(req.method(), 'GET')
    return send([{ id: 1, booking_id: 7, person_name: 'Archive Walker' }])
  }
  if (endpoint === '/payments/booking/7' || endpoint === '/refunds/payment/9') {
    historyReads++
    assert.equal(req.method(), 'GET')
    return send(endpoint === '/payments/booking/7' ? [{ id: 9, booking_id: 7, amount: 12.5, payment_date: '2025-04-12' }]
      : [{ id: 10, payment_id: 9, amount: 0.05, refund_date: null }])
  }
  if (endpoint === '/payments' || endpoint === '/refunds') {
    assert.equal(req.method(), 'GET')
    assert.equal(url.searchParams.get('after'), '0')
    return send(endpoint === '/payments' ? [{ id: 9, booking_id: 7, amount: 12.5, payment_date: '2025-04-12' }]
      : [{ id: 10, payment_id: 9, amount: 0.05, refund_date: null }])
  }
  if (endpoint === '/trips' || endpoint === '/bookings') {
    assert.equal(req.method(), 'GET')
    assert.equal(url.searchParams.get('after'), '0')
    return send([{ id: 7, trip_name: endpoint === '/trips' ? 'Original trip' : 'Club booking', participants: 3,
      from_date: '2025-06-13T00:00:00Z', to_date: '2025-06-15T00:00:00Z' }])
  }
  if (endpoint === '/myBookings') {
    assert.equal(req.method(), 'GET')
    assert.equal(url.searchParams.get('limit'), '25')
    const item = { id: 7, trip_name: 'Old alpine weekend', from_date: '2025-06-13T00:00:00Z',
      to_date: '2025-06-15T00:00:00Z', booking_status: 'Confirmed', has_payment_history: true,
      trip_id: 3, booking_price: '12.50', currency: null, booking_cost: '999.99', trip_to_date: '2025-06-14' }
    return url.searchParams.get('after') === '0' ? route.fulfill({ headers: { 'X-Next-Cursor': '7' }, json: [item] })
      : send([{ ...item, id: 8, trip_name: 'Second archived trip', booking_price: null, to_date: item.from_date }])
  }
  if (endpoint === '/tm2/trip-updates' || endpoint === '/tm2/trip-updates/leading') return send([])
  if (endpoint === '/tm2/trip-notices') return send([])
  if (endpoint === '/tm2/events') {
    if (url.searchParams.get('after') === '0') return route.fulfill({ headers: { 'X-Next-Cursor': '11' },
      json: [{ ...trip, id: 11, name: 'Lake Rotoiti' }] })
    return send([trip])
  }
  if (endpoint === '/tm2/events/admin/choices') {
    if (choicesUnavailable) {
      choicesUnavailable = false
      return route.fulfill({ status: 503 })
    }
    return send({ booking_policy:bookingPolicy,trip_types:[{id:2,name:'Skiing'}], leaders: [{ id: 7, name: 'Alex Example' }], committees: [{ id: 9, name: 'Club committee' }],
      products: [{ id: 25, name: 'Lodge', variants: [{ id: 81, name: 'Single bunk' }] }],
      questionnaires: [{ id: 39, name: 'Alpine questions v3' }] })
  }
  if (endpoint === '/tm2/events/admin' && req.method() === 'POST') {
    eventDraft = { ...req.postDataJSON(), state: 'draft', id: 33, version: 1 }
    return route.fulfill({ status: 201, json: { id: 33 } })
  }
  if (endpoint === '/tm2/events/admin/33/products') {
    if (req.method() === 'GET') return send(reservations)
    if (productConflict) {
      productConflict = false
      return route.fulfill({ status: 409, json: { error: { code: 'event_product_conflict' } } })
    }
    const input = req.postDataJSON()
    reservations = [{ ...input, id: input.product_id, name: 'Lodge', reserved_dates: 3 }]
    return route.fulfill({ status: 201, json: { reserved_dates: 3 } })
  }
  if (endpoint === '/tm2/events/admin/33/publish') {
    publishInput = req.postDataJSON()
    if (stale) {
      stale = false
      eventDraft.version++
      return route.fulfill({ status: 409, json: { error: { code: 'stale_record' } } })
    }
    eventDraft.state = 'published'
    eventDraft.questionnaire_revision_id = publishInput.questionnaire_revision_id
    return route.fulfill({ status: 204 })
  }
  if (endpoint === '/tm2/events/admin') return send(eventDraft ? [eventDraft] : [{ ...trip, state: 'draft', booking_opens_at: trip.starts_at,
    booking_closes_at: trip.ends_at }])
  if (endpoint === '/tm2/events/12/booking-form') return send({ id: 12, starts_on: '2027-05-01',
    ends_on: '2027-05-03', questionnaire_revision_id: 14,
    questions: [{ key: 'note', label: 'Trip note', type: 'text', required: true }] })
  if (endpoint === '/tm2/events/12/participant-offers') return send([offer])
  if (endpoint === '/tm2/booking-participants') return send([{ id: 52, name: 'Rob Example' }])
  if (endpoint === '/tm2/events/12/bookings') {
    draft = req.postDataJSON()
    return send({ booking_id: 17, amount_minor: 5000, currency: 'NZD' })
  }
  if (endpoint === '/tm2/direct-offers') return send([offer])
  if (endpoint === '/tm2/bookings/direct') {
    hire = req.postDataJSON()
    return send({ booking_id: 18, amount_minor: 2500, currency: 'NZD' })
  }
  if (endpoint === '/tm2/bookings') return send([{ id: 7, event_id: 12, title: trip.name,
    state: 'draft', start_date: '2027-05-01', end_date: '2027-05-03', amount_minor: 5000, currency: 'NZD' }])
  faults.push(path)
  return route.fulfill({ status: 404 })
})

const page = await context.newPage()
context.setDefaultTimeout(5000)
const button = (name, p = page) => p.getByRole('button', { name, exact: true })
async function checkWidth(p, width, section = 'c2') {
  await p.setViewportSize({ width, height: 840 })
  await p.evaluate(() => window.scrollTo(0, 0))
  await p.evaluate(() => document.fonts.ready)
  await p.waitForTimeout(400)
  assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'overflow ' + width)
  if (process.env.CLIENT2_SCREENSHOTS) await p.screenshot({ path: join(tmpdir(), 'tm-' + section + '-' + width + '.png'), fullPage: true })
}
async function choose(label, name) {
  await page.locator('.v-field').filter({ hasText: label }).first().click()
  await page.getByRole('listbox', { name: label }).getByRole('option', { name, exact: true }).click()
}
async function confirmAction(label) {
  page.once('dialog', dialog => dialog.accept())
  await button(label).click()
}
async function checkTripAdmin() {
  await page.goto(base + 'admin/events')
  await page.getByText('Original trip', { exact: true }).waitFor()
  await button('View details').click()
  await page.getByText('Participants · 3').waitFor()
  await page.getByText('Booking window', { exact: true }).click()
  assert.equal(await page.getByText('Create trip', { exact: true }).count(), 0)
  await page.goto(base + 'admin/events/new')
  await page.getByText(/read-only access/).waitFor()
  assert.equal(await button('Save trip draft').count(), 0)
  adminWrite = true
  choicesUnavailable = true
  await page.goto(base + 'admin/events')
  await page.getByText('Create trip', { exact: true }).click()
  await button('Retry').click()
  await page.getByLabel('Trip name').fill('Winter weekend')
  await page.getByLabel('Location',{exact:true}).fill('Mountain hut')
  await choose('Trip type','Skiing')
  await choose('Trip leader', 'Alex Example')
  await choose('Committee', 'Club committee')
  const values = ['2032-07-02T18:00', '2032-07-04T17:00', '2032-05-01T08:00', '2032-07-01T12:00', '2032-06-29T17:00']
  await page.getByLabel('Trip start',{exact:true}).fill(values[0])
  await page.getByLabel('Trip finish',{exact:true}).fill(values[1])
  await button('Adjust dates').click()
  assert.equal(await page.getByLabel('Bookings close',{exact:true}).inputValue(),'2032-06-27T18:00')
  assert.equal(await page.getByLabel('Cancellation cutoff',{exact:true}).inputValue(),'2032-06-27T18:00')
  await page.getByRole('checkbox',{name:'Open bookings on publication'}).uncheck()
  for (const [i, value] of values.slice(2).entries()) await page.locator('input[type=datetime-local]').nth(i+2).fill(value)
  await button('Hide dates').click()
  await page.getByText('18.5%',{exact:true}).waitFor()
  await button('Adjust penalty').click()
  await page.getByLabel('Late penalty (%)').fill('12.35')
  for (const width of [320, 390, 768, 1200]) await checkWidth(page, width, 'create')
  await button('Save trip draft').click()
  await page.getByText('Reserved products', { exact: true }).waitFor()
  assert.equal(eventDraft.starts_at, '2032-07-02T18:00:00+12:00')
  assert.equal(eventDraft.ends_at, '2032-07-04T17:00:00+12:00')
  assert.equal(eventDraft.booking_opens_at, '2032-05-01T08:00:00+12:00')
  assert.equal(eventDraft.leader_user_id, 7)
  assert.equal(eventDraft.committee_group_id, 9)
  assert.equal(eventDraft.response_retention_months, 6)
  assert.equal(eventDraft.cancellation_penalty_bps, 1235)
  assert.ok(await button('Publish trip').isDisabled())
  await choose('Product', 'Lodge')
  await choose('Available variants', 'Single bunk')
  await page.keyboard.press('Escape')
  await confirmAction('Reserve product')
  await page.getByText(/already assigned/).waitFor()
  await confirmAction('Reserve product')
  await page.getByText(/3 dates · Required/).waitFor()
  assert.deepEqual(reservations[0].variant_ids, [81])
  assert.equal(reservations[0].id, 25)
  await choose('Questionnaire revision', 'Alpine questions v3')
  for (const width of [320, 390, 768, 1200]) await checkWidth(page, width, 'setup')
  await confirmAction('Publish trip')
  await page.getByText(/This trip changed/).waitFor()
  assert.ok(await button('Publish trip').isDisabled())
  assert.deepEqual(publishInput, { questionnaire_revision_id: 39, version: 1 })
  await page.getByText('Alpine questions v3', { exact: true }).first().waitFor()
  await confirmAction('Reload trip')
  await choose('Questionnaire revision', 'Alpine questions v3')
  await confirmAction('Publish trip')
  await page.getByText(/Trip published/).waitFor()
  assert.deepEqual(publishInput, { questionnaire_revision_id: 39, version: 2 })
  await page.getByText('published', { exact: true }).waitFor()
  assert.equal(await button('Publish trip').count(), 0)
  adminWrite = false
  eventDraft.state = 'draft'
  await page.reload()
  await page.getByText('Reserved products', { exact: true }).waitFor()
  assert.equal(await button('Publish trip').count(), 0)
  assert.equal(await button('Reserve product').count(), 0)
}
try {
  await page.goto(base)
  await checkRegistration(page, button, fixture)
  await page.getByLabel('Username or email').fill('test@example.invalid')
  await button('Send sign-in code').click()
  await page.getByLabel('Email code').fill('synthetic')
  await button('Sign in').click()
  await page.getByText('Travers Valley').waitFor()
  await page.getByText('Manage trips').waitFor()
  for (const w of [1200, 768, 390, 320]) await checkWidth(page, w)
  await page.setViewportSize({ width: 1200, height: 840 })
  await page.getByRole('textbox', { name: 'Search trips' }).fill('Travers')
  await page.getByText('Lake Rotoiti').waitFor({ state: 'detached' })
  const opened = context.waitForEvent('page')
  await page.getByRole('link', { name: /View Travers/ }).click()
  const tab = await opened
  await button('Make a booking', tab).click()
  await tab.getByLabel('Trip note', { exact: false }).fill('First')
  await tab.locator('.v-select').filter({ hasText: 'Hut' }).first().click()
  await tab.getByRole('option', { name: /Adult/ }).click()
  await button('Add person', tab).click()
  const lookup = tab.getByRole('combobox', { name: 'Find a club account' })
  await lookup.fill('Rob')
  await tab.getByRole('option', { name: 'Rob Example' }).waitFor()
  await lookup.press('ArrowDown')
  await tab.locator('[role=option]:focus').waitFor()
  await tab.keyboard.press('Enter')
  await tab.locator('.v-select').filter({ hasText: 'Hut' }).nth(1).click()
  await tab.getByRole('option', { name: /Adult/ }).click()
  await tab.getByLabel('Trip note').nth(1).fill('Second')
  await button('Add person', tab).click()
  await tab.locator('.v-select').filter({ hasText: 'Participant type' }).last().click()
  await tab.getByRole('option', { name: 'Guest' }).click()
  await tab.getByLabel('Guest name').fill('Fictional guest')
  await tab.getByLabel('Birth date').fill('1990-01-01')
  await button('Check guest rates', tab).click()
  await tab.locator('.v-select').filter({ hasText: 'Hut' }).nth(2).click()
  await tab.getByRole('option', { name: /Adult/ }).click()
  await tab.getByLabel('Trip note').nth(2).fill('Third')
  await button('Save draft', tab).click()
  await tab.getByText(/Booking #17 saved/).waitFor()
  assert.equal(draft.questionnaire_revision_id, 14)
  assert.equal(draft.people[0].choices[0].price_minor, 2500)
  assert.equal(draft.people[0].account_id, user.user_id)
  assert.equal(draft.people[1].account_id, 52)
  assert.equal(draft.people[2].display_name, 'Fictional guest')
  assert.equal(draft.people[2].account_id, undefined)
  assert.deepEqual(draft.people.map(p => p.answers.note), ['First', 'Second', 'Third'])
  await button('Close', tab).click()
  await page.getByText('Equipment hire', { exact: true }).first().click()
  await button('Select').click()
  const prompt = page.waitForEvent('dialog')
  const cancel = button('Close').click()
  await (await prompt).dismiss()
  await cancel
  await button('Save draft').click()
  await page.getByText(/Booking #18 saved/).waitFor()
  assert.equal(hire.variant_id, 6)
  assert.equal(hire.price_minor, 2500)
  await page.goto(base + 'bookings')
  await page.getByText('NZ$50.00').waitFor()
  await page.getByText('Old alpine weekend').waitFor()
  assert.equal(historyReads, 0)
  await page.setViewportSize({ width: 375, height: 812 })
  await button('View details').focus()
  await page.keyboard.press('Enter')
  await page.getByText('Recorded price 12.50').waitFor()
  await page.getByText(/Currency not recorded/).waitFor()
  await page.getByText(/Booking dates fall outside/).waitFor()
  await page.getByText('Archive Walker').waitFor()
  await button('View refunds').click()
  await page.getByText(/Refund #10.*0\.05/).waitFor()
  assert.equal(historyReads, 2)
  assert.equal(await page.getByText(/999\.99/).count(), 0)
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  await page.locator('main a[href$="/history"]').click()
  await page.getByRole('heading', { name: 'Previous records', exact: true }).waitFor()
  await page.getByText('Old alpine weekend').waitFor()
  await page.setViewportSize({ width: 375, height: 812 })
  await button('Next').focus()
  await page.keyboard.press('Enter')
  await page.getByText('Second archived trip').waitFor()
  await button('View details').click()
  await page.getByText('Price not recorded').waitFor()
  await page.getByText('Check the original booking dates.').waitFor()
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  await button('Previous').click()
  await page.getByText('Old alpine weekend').waitFor()
  await page.setViewportSize({ width: 1200, height: 840 })
  await choose('Show records', 'Trips')
  await page.getByText('Original trip', { exact: true }).waitFor()
  await choose('Show records', 'All bookings')
  await page.getByText('Club booking', { exact: true }).waitFor()
  await choose('Show records', 'Payments')
  await page.getByText('Amount 12.50').waitFor()
  await page.getByText('Booking #7', { exact: true }).waitFor()
  await choose('Show records', 'Refunds')
  await page.getByText('Amount 0.05').waitFor()
  await page.getByText('Payment #9', { exact: true }).waitFor()
  await page.goto(base + 'admin/fees')
  await page.getByText('2 schedules').waitFor()
  await page.locator('summary').filter({ hasText: 'Winter weekends' }).focus()
  await page.keyboard.press('Enter')
  await page.getByText('NZ$27.25 per day').waitFor()
  await page.setViewportSize({ width: 375, height: 812 })
  await choose('Fee type', 'Equipment hire')
  await page.getByLabel('Search schedules or stock codes').fill('tent-2')
  await page.getByText('1 schedule', { exact: true }).waitFor()
  await page.locator('summary').filter({ hasText: 'Club tents' }).click()
  await page.getByText('NZ$10.50 per day').waitFor()
  await page.getByText(/Adult member.*pool capacity 5/).waitFor()
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
  await page.setViewportSize({ width: 1200, height: 840 })
  await checkTripAdmin()
  adminWrite = true
  await checkPlanning({page,base,button,choose,confirmAction,checkWidth,bookingPolicy})
  adminWrite = false
  await checkSystem({ page, base, button, choose, confirmAction, checkWidth, fixture })
  await checkMembership({ page, base, button, choose, confirmAction, checkWidth })
  admin = false
  const count = fixture.calls.length
  for (const path of ['admin/memberships','admin/memberships/approvals','admin/memberships/policy','admin/memberships/cycles','admin/memberships/fees','admin/memberships/deposits','system','system/users','system/groups','system/audit','system/operations','system/lists','system/email','system/appearance']) {
    await page.goto(base + path)
    await page.getByText('Access unavailable').waitFor()
    assert.equal(fixture.calls.length, count)
  }
  const reads = historyReads
  await page.goto(base + 'bookings')
  await button('View details').click()
  await page.getByText('Archive Walker').waitFor()
  assert.equal(await button('View refunds').count(), 0)
  assert.equal(historyReads, reads)
  write = false
  await page.goto(base + 'bookings')
  await page.getByText('NZ$50.00').waitFor()
  assert.equal(await page.getByText('Old alpine weekend').count(), 0)
  await page.goto(base + 'admin/fees')
  await page.getByText('Access unavailable').waitFor()
  assert.equal(await page.getByText('Fees and stock').count(), 0)
  await page.goto(base + 'history')
  await page.getByText('Access unavailable').waitFor()
  assert.equal(await page.getByText('Old alpine weekend').count(), 0)
  await page.goto(base + 'admin/events')
  await page.getByText('Access unavailable').waitFor()
  await page.goto(base + 'trips/12')
  await page.getByRole('heading', { name: trip.name }).waitFor()
  assert.equal(await button('Make a booking').count(), 0)
  await button('Account menu').click()
  await page.getByText('Sign out', { exact: true }).click()
  await page.getByLabel('Username or email').waitFor()
  assert.equal(active, false)
  await button('Use password and code').click()
  await button('Forgot password?').click()
  await page.getByLabel('Email address').fill('test@example.invalid')
  await button('Send reset code').click()
  await page.getByLabel('Email code').fill('synthetic')
  await page.getByLabel('New password').fill('fictional-demo')
  await button('Reset password').click()
  await page.getByLabel('Password', { exact: true }).fill('fictional-demo')
  await button('Send sign-in code').click()
  await page.getByLabel('Email code').fill('synthetic')
  await button('Sign in').click()
  await page.getByRole('heading', { name: trip.name }).waitFor()
  expired = true
  await page.goto(base + 'bookings')
  await page.getByLabel('Username or email').waitFor()
  assert.equal(await page.getByText('NZ$50.00').count(), 0)
  assert.deepEqual(faults, [])
  console.log('Passed session, trip, booking, hire, membership, administration, expiry and responsive checks')
} catch (error) {
  console.error('Page errors', faults)
  throw error
} finally {
  await browser.close()
}
