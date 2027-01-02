import assert from 'node:assert/strict'

// All requests run through the browser suite's isolated fictional club.
export function systemFixture() {
  let stale = true
  let protectLast = true
  let memberships = []
  let grants = []
  let account = { id: 83, name: 'Test Walker', username: 'walker', version: 4, user_account_status_id: 0,
    member_status_id: 0, user_age_group_id: 3, user_birth_date: '1994-05-03T00:00:00Z',
    email: 'walker@example.invalid', user_address: '', member_code: 'M1', user_account_hidden: true }
  let profile = { ...account, id: 51, user_birth_date: '0001-01-01T00:00:00Z' }
  const group = { id: 9, name: 'Trip leaders', version: 3, description: 'Leaders' }
  const theme = { name: 'Alpine Club', primary: '#096b60', text: '#172f32', background: '#f3f7f6', surface: '#ffffff', font: 'system' }
  const calls = []
  const permissions = ['users','securityGroup','securityUserGroup','securityGroupResource','securityResource',
    'securityAccessLevel','securityAccessScope','userAgeGroups','siteAppearance','securityAudit','operations','gmailcert','myProfile']
  return {
    calls,
    permissions: admin => permissions.filter(name => admin || ['users','myProfile','userAgeGroups'].includes(name))
      .flatMap(resource => ['GET','POST','PUT','DELETE'].map(access_level => ({
        user_id: 51, resource, access_level, access_scope: admin && resource !== 'myProfile' ? 'any' : 'own',
      }))),
    async handle(route, path, url) {
      const req = route.request()
      const method = req.method()
      const send = json => route.fulfill({ json })
      if (!permissions.some(key => path === '/' + key || path.startsWith('/' + key + '/')) &&
          !['/auth/register','/auth/verify-registration','/auth/oauth/complete-registration'].includes(path)) return false
      calls.push(method + ' ' + path)
      if (path === '/userAgeGroups') return send([
        {id:1,age_group:'Life'}, {id:3,age_group:'Adult',age:'[18,65)'}, {id:4,age_group:'Senior',age:'[65,)'},
      ])
      if (path === '/auth/register') {
        assert.equal(req.postDataJSON().user_account_hidden, false)
        assert.equal(req.postDataJSON().user_birth_date, '1994-05-02T00:00:00Z')
        assert.equal('user_age_group_id' in req.postDataJSON(), false)
        return send({})
      }
      if (path === '/auth/oauth/complete-registration') {
        assert.equal(req.postDataJSON().birth_date, '1994-05-02')
        assert.equal('user_age_group_id' in req.postDataJSON(), false)
        return send({})
      }
      if (path === '/auth/verify-registration') return send({ status: 'account_verified' })
      if (path === '/myProfile') {
        if (method === 'PUT') {
          const body = req.postDataJSON()
          assert.equal(body.version, profile.version)
          assert.equal('id' in body || 'member_code' in body || 'user_age_group_id' in body, false)
          assert.equal(body.user_birth_date, '1992-02-29')
          assert.equal(body.user_account_hidden, true)
          profile = { ...profile, ...body, user_birth_date: body.user_birth_date + 'T00:00:00Z', version: profile.version+1 }
          return send({ status: 'ok' })
        }
        return send(profile)
      }
      if (path === '/users') {
        if (method === 'POST') {
          assert.equal('user_age_group_id' in req.postDataJSON(), false)
          assert.equal(req.postDataJSON().member_status_id, 2)
          assert.equal(req.postDataJSON().user_account_status_id, 0)
          return send(84)
        }
        assert.equal(url.searchParams.get('limit'), '25')
        return send([account])
      }
      if (path === '/users/lookup') return send([{ id: account.id, name: account.name, username: account.username }])
      if (path === '/users/83') {
        if (method === 'GET') return send([account])
        const body = req.postDataJSON()
        assert.equal(method, 'PUT')
        assert.equal(body.version, account.version)
        assert.equal(body.user_birth_date, '1970-04-05T00:00:00Z')
        assert.equal('user_age_group_id' in body, false)
        assert.equal(body.member_status_id, 0)
        assert.equal(body.user_account_status_id, 2)
        assert.equal(req.headers()['x-change-reason'], 'Club review')
        if (stale) { stale = false; return route.fulfill({ status: 409, json: { error: { code: 'stale_record' } } }) }
        account = { ...account, ...body, version: 5 }
        return send(account)
      }
      if (path === '/users/83/approval-email') return send({ queued: true })
      if (path === '/users/account-status-choices') return send([{ id: 0, status: 'New' }, { id: 2, status: 'Active' }])
      if (path === '/users/member-status-choices') {
        assert.equal(url.searchParams.get('offset'), '0')
        return send([{ id: 1, status: 'Yes' }, { id: 2, status: 'No' }])
      }
      if (path === '/securityGroup') return send([group])
      if (path === '/securityUserGroup') {
        if (method === 'GET') { assert.equal(url.searchParams.get('user_id'), '83'); return send(memberships) }
        assert.deepEqual(req.postDataJSON(), { user_id: 83, group_id: 9, version: 0 })
        memberships = [{ id: 7, user_id: 83, group_id: 9, group_name: group.name, version: 1 }]
        return send(7)
      }
      if (path === '/securityUserGroup/7') {
        assert.equal(url.searchParams.get('version'),'1')
        if (method === 'DELETE' && protectLast) {
          protectLast = false
          return route.fulfill({ status: 409, json: { error: { code: 'security_admin_required' } } })
        }
        if (method === 'DELETE') memberships = []
        return send(memberships)
      }
      if (path === '/securityGroupResource') {
        if (method === 'GET') { assert.equal(url.searchParams.get('group_id'), '9'); return send(grants) }
        const body = req.postDataJSON()
        assert.deepEqual(body, { group_id: 9, resource_id: 12, access_level_id: 1, access_scope_id: 2, version: 0 })
        grants = [{ ...body, id: 25, version: 1, resource: 'trips', access_level: 'get', access_scope: 'any' }]
        return send(25)
      }
      if (path === '/securityResource') return send([{ id: 12, name: 'Club trips', system_key: 'trips' }])
      if (path === '/securityAccessLevel') return send([{ id: 1, name: 'Read', system_key: 'GET' }])
      if (path === '/securityAccessScope') return send([{ id: 2, name: 'All records', system_key: 'any' }, { id: 1, name: 'Own records', system_key: 'own' }])
      if (path === '/siteAppearance') {
        if (method === 'PUT') {
          const body = req.postDataJSON()
          assert.equal(body.version, 2)
          assert.equal(body.action, 'publish')
          Object.assign(theme, body.theme)
        }
        return send({ theme, version: 2, canRestore: true })
      }
      if (path === '/gmailcert') return send({ email_addr: 'club@example.invalid', gmail_loaded: true, can_reconnect: true })
      if (path === '/securityAudit') {
        const entry = { recorded_at: '2026-12-30T00:00:00Z', resource: 'st_group', operation: 'UPDATE', actor_id: '51', record_id: 9, id: '901' }
        if (url.searchParams.get('before') === '0') return route.fulfill({ json: [entry], headers: { 'X-Next-Cursor': '901' } })
        assert.equal(url.searchParams.get('before'), '901')
        return send([{ ...entry, id: '900', actor_id: null, operation: 'INSERT' }])
      }
      if (path === '/operations') return send({ checked_at: '2026-12-30T00:00:00Z', database_pool: { in_use: 3, idle: 2 }, integration_alerts: ['Delivery unavailable'],
        permissions: { resources: 43, required: 20, missing_required: 0, missing_references: 0, policy_matches: true, effective_admin: true,
          active_sysadmin: true, missing_defaults: 1, extra_grants: 0, unsupported: 2 } })
      return false
    },
  }
}

export async function checkSystem({ page, base, button, choose, confirmAction, checkWidth, fixture }) {
  const field = label => page.getByLabel(label, { exact: true })
  const text = name => page.getByText(name, { exact: true })
  await page.goto(base + 'system')
  await page.getByRole('heading', { name: 'System administration' }).waitFor()
  for (const width of [1366, 375]) await checkWidth(page, width, 'system')
  await page.getByRole('link', { name: /Users Manage accounts/ }).click()
  await button('Add user').click()
  await field('Full name').fill('New Walker')
  await field('Username').fill('newwalker')
  await field('Email address').fill('test@example.invalid')
  await choose('Account status','New')
  await choose('Membership status','No')
  await button('Save user').click()
  await text('Created user #84').waitFor()
  const searched = page.waitForResponse(r => r.url().includes('/users/lookup'))
  await field('Search by name or username').fill('wal')
  await searched
  await button('Manage user').click()
  await text('No memberships yet.').waitFor()
  assert.equal(await field('Age group').count(), 0)
  await text('Age group today · Adult').waitFor()
  await field('Date of birth').fill('1948-02-29')
  await text('Age group today · Senior').waitFor()
  await checkWidth(page, 320, 'user')
  await button('Add to group').click()
  await choose('Security group','Trip leaders')
  await confirmAction('Save membership')
  await button('Remove membership').waitFor()
  await confirmAction('Remove membership')
  await page.getByText(/At least one active account/).waitFor()
  await confirmAction('Remove membership')
  await text('No memberships yet.').waitFor()
  await field('Full name').fill('Updated Walker')
  await field('Date of birth').fill('1970-04-05')
  await choose('Account status','Active')
  await field('Reason for account change').fill('Club review')
  await button('Save user').click()
  await page.getByText(/Your edits are still here/).waitFor()
  assert.equal(await field('Full name').inputValue(), 'Updated Walker')
  await button('Save user').click()
  await text('Account updated.').waitFor()
  await button('Manage user').click()
  await confirmAction('Send approval email')
  await text('Approval email queued.').waitFor()
  await page.goto(base + 'system/groups')
  await button('Permissions').focus()
  await page.keyboard.press('Enter')
  await button('Add grant').click()
  await choose('Resource','Club trips')
  await choose('Method','Read')
  await choose('Scope','All records')
  await confirmAction('Save grant')
  await text('trips · GET · any').waitFor()
  await checkWidth(page, 375, 'grants')
  await page.goto(base + 'system/lists')
  await text('[18,65)').waitFor()
  await page.locator('.record').filter({has: text('[18,65)')}).getByRole('button', {name:'Edit', exact:true}).click()
  assert.equal(await field('Age range').inputValue(), '[18,65)')
  await button('Cancel').click()
  await page.goto(base + 'system/audit')
  await text('User #51').waitFor()
  await button('Older').click()
  await text('No user ID recorded').waitFor()
  await checkWidth(page, 320, 'audit')
  await button('Newer').click()
  await text('Updated').waitFor()
  await page.goto(base + 'system/operations')
  await text('Delivery unavailable').waitFor()
  await text('All 20 required SysAdmin permissions are present.').waitFor()
  await text('Review differences from a new installation').focus()
  await page.keyboard.press('Enter')
  await text('Unsupported grants across all groups · 2').waitFor()
  await checkWidth(page, 1280, 'permission-integrity')
  await checkWidth(page, 320, 'permission-integrity-mobile')
  await page.goto(base + 'system/email')
  await text('club@example.invalid').waitFor()
  await checkWidth(page, 320, 'email')
  await page.goto(base + 'system/appearance')
  await field('Club name').fill('New alpine name')
  await field('primary').fill('#ffffff')
  assert.ok(await button('Publish').isDisabled())
  await field('primary').fill('#096b60')
  await checkWidth(page, 320, 'appearance')
  const published = page.waitForResponse(r => r.url().endsWith('/siteAppearance') && r.request().method() === 'GET')
  await confirmAction('Publish')
  await published
  await field('Club name').waitFor()
  assert.equal(await field('Club name').inputValue(), 'New alpine name')
  await page.goto(base + 'profile')
  const birthday = field('Date of birth')
  await birthday.waitFor()
  assert.equal(await birthday.inputValue(), '')
  await birthday.fill('1899-12-31')
  await text('Enter a date on or after 1 January 1900.').waitFor()
  await birthday.fill('2999-01-01')
  await text('Date of birth cannot be in the future.').waitFor()
  await button('Save profile').click()
  assert.equal(fixture.calls.includes('PUT /myProfile'), false)
  assert.ok(await birthday.evaluate(el => document.activeElement === el))
  for (const width of [1200, 320]) await checkWidth(page, width, 'profile')
  await birthday.fill('1992-02-29')
  await text('Age group today · Adult').waitFor()
  await field('Full name').fill('Profile Walker')
  await button('Save profile').click()
  await text('Profile updated.').waitFor()
  assert.ok(fixture.calls.includes('PUT /myProfile'))
  await page.reload()
  await birthday.waitFor()
  assert.equal(await birthday.inputValue(), '1992-02-29')
  await text('Age group today · Adult').waitFor()
  await page.setViewportSize({ width: 1200, height: 840 })
}

export async function checkRegistration(page, button, fixture) {
  const home = page.url()
  await button('Create account').click()
  await page.getByLabel('Full name').fill('Test Example')
  await page.getByLabel('Username', { exact: true }).fill('example')
  await page.getByLabel('Email address').fill('example@example.invalid')
  await page.getByLabel('Date of birth').fill('1994-05-02')
  assert.equal(await page.getByLabel('Age group', {exact:true}).count(), 0)
  await page.getByLabel('Hide my account from public listings').uncheck()
  await button('Send verification code').click()
  await page.getByText('example@example.invalid', { exact: true }).waitFor()
  await button('Resend code').click()
  await page.getByLabel('Email code').fill('synthetic')
  await button('Verify registration').click()
  await page.getByRole('heading', { name: 'Awaiting activation' }).waitFor()
  await page.goto(home + '?oauth-register=1')
  await page.getByRole('heading', {name:'Finish Google registration'}).waitFor()
  assert.equal(await page.getByLabel('Age group', {exact:true}).count(), 0)
  await page.getByLabel('Username', {exact:true}).fill('googleexample')
  await page.getByLabel('Date of birth').fill('1994-05-02')
  await button('Finish registration').click()
  await page.getByRole('heading', { name: 'Awaiting activation' }).waitFor()
  assert.equal(fixture.calls.includes('GET /userAgeGroups'), false)
  await button('Back to sign in').click()
  await page.goto(home)
}
