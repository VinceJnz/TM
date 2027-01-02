import assert from 'node:assert/strict'

export async function checkPlanning({page,base,choose,button,confirmAction,checkWidth,bookingPolicy}) {
  let event, included, notice, volunteered = false
  let stale = true, notified = false, policySaved = false
  const change = {id:20,event_id:78,name:'Ski weekend',starts_at:'2032-07-02T09:00:00+12:00',time_zone:'Pacific/Auckland',
    details:'Meet at the west car park.',version:3,sent_at:'2032-06-01T00:00:00Z',recipient:true,withdrawals:[]}
  const handler = async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.split('/tm2/')[1]
    const send = json => route.fulfill({json})
    const done = () => route.fulfill({status:204})
    if (path === 'events/admin/booking-policy') {
      assert.deepEqual(req.postDataJSON(),{version:1,open_days:null,close_days:5,cutoff_days:5,cancellation_penalty_bps:2765})
      if (!policySaved) {
        policySaved = true
        return route.fulfill({status:409,json:{error:{code:'stale_record'}}})
      }
      Object.assign(bookingPolicy,req.postDataJSON(),{version:2})
      return done()
    }
    if (path === 'events/admin/batch') {
      const {rows,commit} = req.postDataJSON()
      if (!commit) return send(rows.map((r,i)=>({status:i===1?'duplicate':'ready'})))
      included = rows
      event = {...rows[0],id:78,state:'draft',version:1}
      return send(rows.map((r,i)=>({status:'created',id:78+i})))
    }
    if (path === 'events/admin') return send([event])
    if (path === 'events/admin/78/products' || path === 'events/admin/78/volunteers') return send([])
    if (path === 'events/admin/78/advertise') {
      event.advertised = true
      event.version++
      notice = {...event,contact:'Club committee',needs_leader:true}
      return done()
    }
    if (path === 'events/admin/78/edit') {
      if (stale) {
        stale = false
        event.version++
        return route.fulfill({status:409,json:{error:{code:'stale_record'}}})
      }
      Object.assign(event,req.postDataJSON())
      event.version++
      return done()
    }
    if (path === 'trip-notices') return send(notice ? [{...notice,interested:volunteered}] : [])
    if (path === 'trip-notices/78/volunteer') {volunteered=req.postDataJSON().interested;return done()}
    if (path === 'trip-updates/leading') return send(notified ? [] : [
      {id:78,name:change.name,starts_at:change.starts_at,time_zone:change.time_zone,details:'Original details',version:2}
    ])
    if (path === 'trip-updates') return send(notified ? [change] : [])
    if (path === 'trip-updates/78') {
      if (req.postDataJSON().action === 'notify') {
        assert.deepEqual(req.postDataJSON(),{action:'notify',details:change.details,version:2})
        notified = true
        return done()
      }
      assert.equal(req.postDataJSON().update_id,20)
      change.response = req.postDataJSON().action
      return done()
    }
    return route.fallback()
  }
  const pattern = '**/custom/v9/tm2/**'
  await page.route(pattern,handler)
  try {
    await page.goto(base+'admin/events/policy')
    const penalty = page.getByLabel('Default late penalty (%)')
    await penalty.fill('100.01')
    assert.ok(await button('Save booking policy').isDisabled())
    await penalty.fill('27.65')
    await checkWidth(page,320,'booking-policy')
    await checkWidth(page,1200,'booking-policy')
    await confirmAction('Save booking policy')
    await page.getByText(/Another administrator changed/).waitFor()
    assert.equal(await penalty.inputValue(),'27.65')
    await confirmAction('Reload policy')
    await page.waitForFunction(() => [...document.querySelectorAll('input[type=number]')].some(i=>i.value==='5') && !document.body.textContent.includes('Another administrator changed'))
    assert.equal(await penalty.inputValue(),'18.5')
    await penalty.fill('27.65')
    await confirmAction('Save booking policy')
    await page.getByText(/Booking policy saved/).waitFor()
    await page.goto(base+'admin/events/series')
    await page.getByLabel('Trip name').fill('Ski weekend')
    await page.getByLabel('Location',{exact:true}).fill('Mountain hut')
    await choose('Trip type','Skiing')
    await choose('Committee','Club committee')
    await choose('Planning group','Club committee')
    await page.getByLabel('Participant limit (optional)').fill('10')
    await page.getByLabel('First trip start').fill('2032-07-02T09:00')
    await page.getByLabel('First trip finish').fill('2032-07-04T16:00')
    await page.getByLabel('Number of trips').fill('3')
    await page.getByText('27.65%',{exact:true}).waitFor()
    await button('Adjust penalty').click()
    await page.getByLabel('Late penalty (%)').fill('0')
    await button('Use club default (27.65%)').click()
    await page.getByText(/3 trips .*16 Jul 2032/).waitFor()
    await checkWidth(page,320,'repeat')
    await checkWidth(page,1200,'repeat')
    await button('Preview series').click()
    await page.getByText(/2 selected/).waitFor()
    await checkWidth(page,320,'series')
    await confirmAction('Create selected drafts')
    await page.getByText(/2 created/).waitFor()
    assert.equal(included.length,2)
    assert.equal(event.leader_user_id,null)
    assert.equal(event.capacity,10)
    assert.deepEqual(included.map(t=>t.cancellation_penalty_bps),[2765,2765])
    assert.equal(event.booking_opens_at,null)
    assert.equal(included[1].booking_opens_at,null)
    assert.equal(included[1].booking_closes_at,'2032-07-11T09:00:00+12:00')
    assert.equal(included[1].cancellation_cutoff_at,included[1].booking_closes_at)
    assert.equal(included[1].starts_at.slice(0,10),'2032-07-16')
    await page.getByText('Open draft #78').click()
    await confirmAction('Advertise trip')
    await page.getByText('Remove notice',{exact:true}).waitFor()
    await page.goto(base+'trips/78')
    assert.equal(await button('Make a booking').count(),0)
    await confirmAction('Volunteer to lead')
    await button('Withdraw offer').waitFor()
    assert.ok(volunteered)
    bookingPolicy.cancellation_penalty_bps = 1200
    await page.goto(base+'admin/events/78/edit')
    await page.getByText('27.65%',{exact:true}).waitFor()
    await page.getByLabel('Trip name').fill('Updated weekend')
    await confirmAction('Save trip changes')
    await page.getByText(/Your edits are still here/).waitFor()
    assert.equal(await page.getByLabel('Trip name').inputValue(),'Updated weekend')
    await confirmAction('Reload trip')
    await choose('Trip leader','Alex Example')
    await button('Adjust penalty').click()
    await page.getByLabel('Late penalty (%)').fill('0')
    await confirmAction('Save trip changes')
    await page.getByText('Reserved products').waitFor()
    assert.equal(event.leader_user_id,7)
    assert.equal(event.cancellation_penalty_bps,0)
    assert.equal(included[1].cancellation_penalty_bps,2765)
    await page.goto(base+'admin/events?month=2032-07')
    await button('Calendar view').click()
    await page.getByRole('button',{name:/^3 Jul 2032/}).click()
    await page.getByText(/Showing trips on/).waitFor()
    await checkWidth(page,320,'trip-calendar')
    await checkWidth(page,1200,'trip-calendar')
    const download = page.waitForEvent('download')
    await button('Export CSV').click()
    const csv = await (await download).path()
    await page.goto(base+'admin/events/import')
    await page.locator('input[type=file]').setInputFiles(csv)
    await page.getByText(/1 selected/).waitFor()
    await button('Back to input').click()
    await page.goto(base+'trip-updates')
    await button('Change details').click()
    await page.getByLabel('Revised trip description').fill(change.details)
    await confirmAction('Notify participants')
    await page.getByText('Trip update recorded.').waitFor()
    assert.ok(notified)
    await page.getByText(change.details).waitFor()
    await confirmAction('Request withdrawal')
    await page.getByText(/until the club confirms/).waitFor()
    assert.equal(change.response,'withdraw')
  } finally {await page.unroute(pattern,handler)}
}
