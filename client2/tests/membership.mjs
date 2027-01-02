import assert from 'node:assert/strict'

export function membershipFixture() {
  const cycle = { id: 7, starts_on: '2026-01-01', ends_on: '2027-01-01' }
  const deposit = { ...cycle, id: 32, cycle_id: 7, member_name: 'Sample Walker', product_name: 'Club', amount_minor: 22, received_on: null }
  const cycles = [cycle]
  const applications = []
  const queue = [{...cycle,id:72,user_id:90,name:'Robin Example',cycle_id:7,requested_at:'2026-01-01T00:00:00Z',status:'pending',version:1}]
  const offer = {cycle_id:7,variant_id:9,product_name:'Annual club fee',variant_name:'Adult · Members',currency:'NZD',amount_minor:0,full_price_minor:0,starts_on:cycle.starts_on,ends_on:cycle.ends_on}
  let paid = false
  let policy = {same_checkout:false,version:2}
  return {
    permissions(admin) {
      const grants = (resource, access_scope, methods) => methods.map(access_level => ({ user_id:51, resource, access_scope, access_level }))
      return [
        ...grants('tm2MembershipOffers','own',['GET','POST']),
        ...(admin ? [
          ...grants('tm2MembershipApprovals','any',['GET','POST']),
          ...grants('tm2MembershipPolicy','any',['GET','PUT']),
          ...grants('tm2MembershipCycles','any',['GET','POST']),
          ...grants('tm2ManualMembershipPayments','any',['GET','POST']),
          ...grants('tm2Catalogue','any',['POST']),
        ] : []),
      ]
    },
    async handle(route, path) {
      const request = route.request()
      const send = json => route.fulfill({ json })
      if (!path.startsWith('/tm2/') || (!path.includes('membership') && path !== '/tm2/catalogue/admin')) return false
      const body = request.method() === 'GET' ? null : request.postDataJSON()
      if (path === '/tm2/membership-approvals') return send(queue)
      if (path === '/tm2/membership-approvals/72') {
        assert.deepEqual(body,{version:1,status:'declined',reason:'Please check your details'})
        Object.assign(queue[0],body)
        return route.fulfill({status:204})
      }
      if (path === '/tm2/membership-policy') {
        if (!body) return send(policy)
        assert.deepEqual(body,{version:2,same_checkout:true})
        policy = {same_checkout:true,version:3}
        return route.fulfill({status:204})
      }
      if (path === '/tm2/membership-summary') return send({active:paid,eligible:false,covered_until:paid?'2026-12-31':null})
      if (path === '/tm2/membership-history') return send(paid ? [{...offer,id:77,state:'confirmed'}] : [])
      if (path === '/tm2/membership-applications') {
        if (body) {
          if (paid) {
            assert.deepEqual(body,{cycle_id:8})
            applications.push({...queue[0],id:75,status:'pending',user_id:51,reason:'',cycle_id:8})
            return send({id:75})
          }
          assert.deepEqual(body,{cycle_id:7})
          applications.push({...queue[0],id:74,status:'pending',user_id:51,reason:''})
          return send({id:74})
        }
        const response = await send(applications)
        if (applications.length) applications[0].status = 'approved'
        return response
      }
      if (path === '/tm2/membership-offers') return send(paid?[{...offer,cycle_id:8,starts_on:'2027-01-01',ends_on:'2028-01-01'}]:[offer])
      if (path === '/tm2/membership-checkout') {
        assert.equal(body.amount_minor,0)
        assert.equal(body.cycle_id,7)
        assert.equal(applications[0].status,'approved')
        paid = true
        return send({state:'confirmed'})
      }
      if (path === '/tm2/catalogue/admin' && body) {
        assert.equal(body.variants[0].price_minor,2150)
        assert.deepEqual(body.variants[0].rates,[{age_group_id:3,is_member:false},{age_group_id:3,is_member:true}])
        return send({ id: 19 })
      }
      if (path === '/tm2/membership-cycles') {
        if (!body) return send(cycles)
        assert.deepEqual(body,{starts_on:'2027-01-01',ends_on:'2028-01-01'})
        cycles.push({ ...body, id: 8 })
        return send(cycles[1])
      }
      if (path === '/tm2/manual-membership-payments') return send([deposit])
      if (path === '/tm2/manual-membership-payments/32') {
        assert.deepEqual(body,{amount_minor:22,received_on:'2026-01-01',deposit_reference:'TEST-32'})
        deposit.received_on = body.received_on
        return route.fulfill({status:204})
      }
      if (path === '/tm2/my-manual-membership-payments') return send([])
      return false
    },
  }
}

export async function checkMembership({page, base, button, choose, confirmAction, checkWidth}) {
  const go = area => page.goto(base + 'admin/memberships/' + area)
  const fill = (name, value) => page.getByLabel(name,{ exact:true }).fill(value)
  await page.goto(base+'admin/memberships')
  await page.getByText('How someone becomes a member').waitFor()
  await page.getByText('Membership fees needed').waitFor()
  await checkWidth(page,320,'membership-overview')
  await page.getByRole('link',{name:'Review applications'}).click()
  await button('Review').focus()
  await page.keyboard.press('Enter')
  assert.ok(await button('Decline').isDisabled())
  await fill('Message to applicant','Please check your details')
  await checkWidth(page,1280,'membership-approvals')
  await checkWidth(page,320,'membership-approvals')
  await confirmAction('Decline')
  await page.getByText('Application declined.').waitFor()
  await go('policy')
  await page.getByRole('checkbox').check()
  await confirmAction('Save policy')
  await page.getByText('Pricing policy saved.').waitFor()
  await page.goto(base + 'membership')
  await button('Apply for membership').waitFor()
  assert.equal(await page.getByText(/Adult · Members/).count(),0)
  await checkWidth(page,320,'membership-apply')
  await confirmAction('Apply for membership')
  await page.getByText('Awaiting approval',{exact:true}).waitFor()
  assert.equal(await button('Confirm free term').count(),0)
  await button('Refresh membership').click()
  await button('Confirm free term').waitFor()
  await checkWidth(page,1280,'membership')
  await checkWidth(page,320,'membership')
  await confirmAction('Confirm free term')
  await page.getByText(/Active through/).waitFor()
  await button('Renew membership').waitFor()
  await checkWidth(page,1200,'membership-renew')
  await confirmAction('Renew membership')
  await page.getByText('Awaiting approval',{exact:true}).waitFor()
  await go('cycles')
  await button('Add cycle').click()
  await fill('First day of cover','2026-12-31')
  await fill('Last day of cover','2027-12-31')
  await page.getByText(/These dates overlap/).waitFor()
  assert.equal(await button('Create cycle').isDisabled(),true)
  await fill('First day of cover','2027-01-01')
  await checkWidth(page,320,'cycles')
  await confirmAction('Create cycle')
  await page.getByText('Membership cycle created.').waitFor()
  await go('fees')
  await button('Add membership fee').click()
  await fill('Membership name','Annual')
  assert.equal(await page.getByLabel('Eligible accounts').count(),0)
  await choose('Age group','Adult')
  await fill('Full fee (NZD)','21.50')
  await fill('Stock code','ANNUAL')
  await checkWidth(page,320,'membership-fees')
  await confirmAction('Publish fees')
  await page.getByText('Membership fees published.').waitFor()
  await go('deposits')
  await button('Record deposit').click()
  await fill('Received amount (NZD)','0.21')
  await fill('Received on','2026-01-01')
  await fill('Unique bank reference','TEST-32')
  assert.equal(await button('Confirm receipt').isDisabled(),true)
  await fill('Received amount (NZD)','0.22')
  await checkWidth(page,320,'deposits')
  await confirmAction('Confirm receipt')
  await page.getByText(/Deposit recorded/).waitFor()
}
