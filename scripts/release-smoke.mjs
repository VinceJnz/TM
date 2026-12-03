const origin = Deno.env.get('API_ORIGIN') || 'https://tm-smoke:8443';
const prefix = '/custom/v9';
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));

function assert(condition, message = 'assertion failed') {
  if (!condition) throw new Error(message);
}
assert.equal = (actual, expected, message = 'unexpected value') =>
  assert(Object.is(actual, expected), `${message}: got ${JSON.stringify(actual)}, expected ${JSON.stringify(expected)}`);
assert.deepEqual = (actual, expected, message = 'unexpected JSON') =>
  assert.equal(JSON.stringify(actual), JSON.stringify(expected), message);
assert.match = (value, pattern, message) => assert(pattern.test(value), message);
assert.fail = message => { throw new Error(message); };

async function request(path, method = 'GET', data, cookie, extra = {}) {
  try {
    const res = await fetch(new URL(path, origin), {
      method, redirect: 'manual', signal: AbortSignal.timeout(12000),
      headers: {'Content-Type': 'application/json', ...(cookie ? {Cookie: cookie} : {}), ...extra},
      body: data ? JSON.stringify(data) : undefined,
    });
    const headers = Object.fromEntries(res.headers);
    headers['set-cookie'] = res.headers.getSetCookie();
    const body = path === '/main.wasm' ? await res.bytes() : await res.text();
    return {status: res.status, headers, body};
  } catch (error) {
    throw new Error(`${method} ${path.split('?')[0]} failed`, {cause: error});
  }
}
let ready = false;
let readinessError;
for (let i = 0; i < 60; i++) {
  try {
    const {status} = await request('/readyz');
    ready = status === 200;
    readinessError = 'HTTP ' + status;
  } catch (error) { readinessError = error.message; }
  if (ready) break;
  await delay(250);
}
assert(ready, 'API never became ready with the restricted runtime role: ' + readinessError);
assert.equal((await request(`${prefix}/bookings`)).status, 401);
assert.equal((await request(`${prefix}/auth/login`, 'POST', {username: 'smoke-member'})).status, 503);
assert.equal((await request(`${prefix}/auth/oauth/login`)).status, 503);
const login = await request(`${prefix}/auth/verify-otp`, 'POST', {token: 'synthetic-release-otp'});
assert.equal(login.status, 200, 'OTP login failed');
function sessionCookie(response) {
  const issued = response.headers['set-cookie']?.find(value => /^session=[^;]/.test(value));
  assert(issued && !/;\s*Domain=/i.test(issued), 'login did not issue a host-only session cookie');
  return issued.split(';')[0];
}
const cookie = sessionCookie(login);
const newTrips = await request(`${prefix}/booking-v2/trips`, 'GET', undefined, cookie);
assert.equal(newTrips.status, 200);
assert.equal(JSON.parse(newTrips.body)[0]?.title, 'Synthetic free hike');
assert(JSON.parse(newTrips.body)[0].end_date > JSON.parse(newTrips.body)[0].date, 'multi-day trip dates were not returned');
assert.equal((await request(`${prefix}/booking-v2/organiser/1/roster`, 'GET', undefined, cookie)).status, 403);
const bookings = await request(`${prefix}/bookings`, 'GET', undefined, cookie);
assert.equal(bookings.status, 200);
assert.equal(JSON.parse(bookings.body).length, 100, 'collection was not bounded');
assert(JSON.parse(bookings.body).every(item => item.owner_id === 1), 'another member booking was exposed');
assert.equal(bookings.headers['x-next-offset'], '100');
const pastBookings = await request(`${prefix}/myBookings?view=schedule&limit=1`, 'GET', undefined, cookie);
assert.equal(pastBookings.status, 200);
assert.deepEqual(JSON.parse(pastBookings.body).map(row=>row.id), [1]);
assert.equal(pastBookings.headers['x-next-offset'], '1');
const filteredBookings = await request(`${prefix}/myBookings?view=schedule&month=2026-01&type=1&limit=1&offset=1`, 'GET', undefined, cookie);
assert.equal(filteredBookings.status, 200);
assert.deepEqual(JSON.parse(filteredBookings.body).map(row=>row.id), [3], 'filter pagination included another member’s booking');
const unmatchedBookings = await request(`${prefix}/myBookings?view=schedule&month=2026-01&type=1&grade=999999`, 'GET', undefined, cookie);
assert.equal(unmatchedBookings.status, 200);
assert.deepEqual(JSON.parse(unmatchedBookings.body), []);
const upcomingBookings = await request(`${prefix}/myBookings?view=schedule&month=upcoming`, 'GET', undefined, cookie);
assert.equal(upcomingBookings.status, 200);
assert.deepEqual(JSON.parse(upcomingBookings.body), []);
const lookup = await request(`${prefix}/bookings/1/bookingPeople/lookup?q=Other%20Member`, 'GET', undefined, cookie);
assert.equal(lookup.status, 200);
const lookupPeople = JSON.parse(lookup.body);
const memberCode = lookupPeople[0]?.member_code;
assert(typeof memberCode === 'string' && memberCode.length > 0, 'booking lookup did not return the member code');
assert.deepEqual(lookupPeople, [{id: 2, name: 'Other Member', username: '', member_code: memberCode, membership: 'member'}]);
const sortedPeople = await request(`${prefix}/bookings/1/bookingPeople/lookup?q=Member`, 'GET', undefined, cookie);
assert.equal(sortedPeople.status, 200);
assert.deepEqual(JSON.parse(sortedPeople.body).map(person => person.id), [2, 1], 'participant search was not ordered by name');
const otherLookup = await request(`${prefix}/bookings/2/bookingPeople/lookup?q=Other%20Member`, 'GET', undefined, cookie);
assert.equal(otherLookup.status, 200);
assert.deepEqual(JSON.parse(otherLookup.body), [], 'another member booking opened a participant lookup');
const singleTrip = await request(`${prefix}/trips/1`, 'GET', undefined, cookie);
const tripList = await request(`${prefix}/trips?pagination=cursor&after=0&limit=100`, 'GET', undefined, cookie);
assert.equal(tripList.status, 200, `trip list failed: ${tripList.body}`);
assert.equal(JSON.parse(tripList.body)[0].trip_name, 'Synthetic trip');
const tripReport = await request(`${prefix}/tripsReport?limit=1`, 'GET', undefined, cookie);
assert.equal(tripReport.status, 200, `Trip List report failed: ${tripReport.body}`);
assert.equal(JSON.parse(tripReport.body)[0].trip_id, 1);
assert.equal(tripReport.headers['x-next-offset'], '1');
const tripReportNext = await request(`${prefix}/tripsReport?limit=1&offset=1`, 'GET', undefined, cookie);
assert.equal(tripReportNext.status, 200);
assert.equal(JSON.parse(tripReportNext.body)[0].person_name, 'Other Member');
assert.equal(singleTrip.status, 200, 'single-record trip query failed');
assert.equal(JSON.parse(singleTrip.body)[0].id, 1);
assert.equal((await request(`${prefix}/refunds`, 'GET', undefined, cookie)).status, 403);
assert.equal((await request(`${prefix}/securityGroup`, 'GET', undefined, cookie)).status, 403);
assert.equal((await request(`${prefix}/operations`, 'GET', undefined, cookie)).status, 403, 'member accessed operational metrics');
assert.equal((await request(`${prefix}/questionnaires`, 'GET', undefined, cookie)).status, 403, 'member accessed the questionnaire library');
assert.equal((await request(`${prefix}/bookings/2/bookingPeople/questionnaire`, 'GET', undefined, cookie)).status, 404, 'member accessed another booking’s questionnaire');
assert.match(bookings.headers['x-request-id'] || '', /^[a-f0-9]{24}$/, 'request correlation header missing');
const asset = await request('/main.wasm');
assert.equal(asset.status, 200);
assert(asset.body.length > 1024 && asset.headers.etag, 'WASM artifact or validator missing');
assert.equal((await request('/main.wasm', 'GET', undefined, undefined, {'If-None-Match': asset.headers.etag})).status, 304);
console.log('API readiness, OTP session, ownership, permission and artifact checks passed');

const browser = new Deno.Command('/usr/local/bin/smoke-chromium', {args: ['--headless', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage', '--ignore-certificate-errors', '--remote-debugging-port=9222', '--user-data-dir=/tmp/tm-chromium', 'about:blank'], clearEnv: true, env: {HOME: '/tmp', PATH: '/usr/bin:/bin'}, stdout: 'null', stderr: 'null'}).spawn();
let socket;
try {
  let target;
  for (let i = 0; i < 60; i++) {
    try { target = await (await fetch('http://127.0.0.1:9222/json/new?about:blank', {method: 'PUT'})).json(); } catch {}
    if (target?.webSocketDebuggerUrl) break;
    await delay(100);
  }
  assert(target?.webSocketDebuggerUrl, 'headless browser unavailable');
  socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {socket.addEventListener('open', resolve, {once: true}); socket.addEventListener('error', reject, {once: true});});
  let sequence = 0;
  const pending = new Map();
  const requests = [];
  const exceptions = [];
  const browserConsole=[];
  socket.addEventListener('message', event => {
    const message = JSON.parse(event.data);
    if (message.id) {
      const resolve = pending.get(message.id);pending.delete(message.id);resolve?.(message);
    }
    if (message.method === 'Network.requestWillBeSent') requests.push(message.params.request.url);
    if (message.method === 'Runtime.exceptionThrown') exceptions.push(message.params.exceptionDetails.exception?.description||message.params.exceptionDetails.text);
    if (message.method === 'Runtime.consoleAPICalled') browserConsole.push(message.params.args.map(a=>a.value??a.description??a.type).join(' '));
  });
  async function send(method, params = {}) {
    const id = ++sequence;
    const result = new Promise(resolve => pending.set(id, resolve));
    socket.send(JSON.stringify({id, method, params}));
    const response = await Promise.race([result, delay(10000).then(() => {throw new Error(`browser command timed out: ${method}`);})]);
    assert(!response.error, `browser command failed: ${method}`);
    return response.result;
  }
  await send('Page.enable'); await send('Runtime.enable'); await send('Network.enable');
  await send('Network.setCookie', {name: 'session', value: cookie.slice('session='.length), url: origin, secure: true, httpOnly: true, sameSite: 'Lax'});
  await send('Page.navigate', {url: `${origin}/?month=2026-01`});
  let rendered = false;
  for (let i = 0; i < 120; i++) {
    const result = await send('Runtime.evaluate', {expression: `!!document.querySelector('#mainContent') && document.querySelector('#userDisplay')?.textContent.includes('Smoke Member') && window.TM_CONFIG?.apiBase === '${prefix}'`, returnByValue: true});
    if (result.result?.value === true) {rendered = true;break;}
    await delay(100);
  }
  if(!rendered){const diagnostic=await send('Runtime.evaluate',{expression:"JSON.stringify({text:document.body.textContent.slice(0,1400),user:document.querySelector('#userDisplay')?.textContent,base:window.TM_CONFIG?.apiBase})",returnByValue:true});assert.fail('WASM did not render the authenticated UI: '+diagnostic.result?.value+' exceptions='+exceptions.join(' | ')+' console='+browserConsole.slice(-12).join(' | '));}
  await waitUI("document.querySelector('#statusOutput') === null && document.querySelector('#statusAnnouncer[role=status][aria-atomic=true]')?.getClientRects().length === 1",'messages box remains or the status live region is unavailable');
  await waitUI("Array.from(document.querySelectorAll('#sideMenu a')).some(a=>a.textContent==='Trip List'&&getComputedStyle(a).display!=='none')",'standard member Trip List menu item is hidden');
  await waitUI("Array.from(document.querySelectorAll('#sideMenu a')).some(a=>a.textContent==='Bookings (New)'&&getComputedStyle(a).display!=='none')",'new booking menu is hidden');
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2'"});
  await waitUI("Array.from(document.querySelectorAll('article')).some(row=>row.getClientRects().length&&row.textContent.includes('Synthetic free hike')&&row.textContent.includes('Bring hiking boots'))",'free hike requirements did not render');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('article button')).find(button=>button.getClientRects().length&&button.textContent==='Confirm booking').click()"});
  await waitUI("Array.from(document.querySelectorAll('article button')).some(button=>button.getClientRects().length&&button.textContent==='Cancel booking')",'free hike booking did not confirm');
  const hireFromTrip = "Array.from(document.querySelectorAll('article button')).find(button=>button.getClientRects().length&&button.textContent==='Hire equipment for this trip')";
  await waitUI(`!!(${hireFromTrip})`,'trip equipment link did not render');
  await send('Runtime.evaluate',{expression:`(${hireFromTrip}).click()`});
  const stockChoice = "Array.from(document.querySelectorAll('label')).find(label=>label.getClientRects().length&&label.textContent.startsWith('Offering '))?.querySelector('select')";
  await waitUI(`(${stockChoice})?.options.length===2`,'equipment stock did not load');
  await send('Runtime.evaluate',{expression:`(() => {const stock=(${stockChoice});stock.selectedIndex=1;stock.dispatchEvent(new Event('change',{bubbles:true}));})()`});
  const variantChoice = "Array.from(document.querySelectorAll('label')).find(label=>label.getClientRects().length&&label.textContent.startsWith('Variant '))?.querySelector('select')";
  await waitUI(`(${variantChoice})?.options.length===2`,'equipment variant did not load');
  await waitUI(`(${variantChoice})?.options[1]?.textContent.includes('Free')`,'equipment variant did not show the effective rate');
  await send('Runtime.evaluate',{expression:`(() => {const variant=(${variantChoice});variant.selectedIndex=1;variant.closest('form').requestSubmit();})()`});
  const freeStock = "Array.from(document.querySelectorAll('article button')).find(button=>button.getClientRects().length&&button.textContent==='Confirm free reservation')";
  await waitUI(`!!(${freeStock})`,'free equipment quote did not render');
  await send('Runtime.evaluate',{expression:`(${freeStock}).click()`});
  await waitUI("Array.from(document.querySelectorAll('article')).some(row=>row.getClientRects().length&&row.textContent.includes('Synthetic tent')&&row.textContent.includes('Confirmed'))",'equipment confirmation did not render');
  const membershipOrder = await request(`${prefix}/booking-v2/membership`, 'POST', {
    plan_id: 1, starts_on: JSON.parse(newTrips.body)[0].date,
  }, cookie);
  assert.equal(membershipOrder.status, 201, 'could not quote life membership');
  const lifeOrder = JSON.parse(membershipOrder.body);
  assert.equal(lifeOrder.charging_unit, 'lifetime');
  assert.equal((await request(`${prefix}/booking-v2/reservations/${lifeOrder.id}`, 'POST', undefined, cookie)).status, 404);
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2membership'"});
  await waitUI("Array.from(document.querySelectorAll('article')).some(row=>row.getClientRects().length&&row.textContent.includes('Synthetic life membership'))",'membership quote did not render');
  await send('Runtime.evaluate',{expression:`(${freeStock}).click()`});
  await waitUI("Array.from(document.querySelectorAll('article')).some(row=>row.getClientRects().length&&row.textContent.includes('Lifetime from')&&row.textContent.includes('Confirmed'))",'life membership confirmation did not render');
  const menuClose=await send('Runtime.evaluate',{expression:"document.querySelector('#menuIcon').click();const close=document.querySelector('#sideMenuClose');const valid=close?.textContent===String.fromCharCode(0x00d7)&&close.getAttribute('aria-label')==='Close menu'&&document.querySelector('#sideMenu').style.width==='250px';const route=location.hash;close.click();valid&&document.querySelector('#sideMenu').style.width==='0px'&&location.hash===route",returnByValue:true});
  assert.equal(menuClose.result?.value,true,'side menu close symbol or action is incorrect');
  const safeUserText=await send('Runtime.evaluate',{expression:"window.__tmXss!==true && !document.querySelector('#userDisplay img') && document.querySelector('#userDisplay').textContent.includes('<img')",returnByValue:true});
  assert.equal(safeUserText.result?.value,true,'stored profile markup executed or was interpreted as HTML');
  await send('Runtime.evaluate',{expression:"location.hash='/myprofile'"});
  await waitUI("document.querySelector('#myProfileEditForm.tm-member-form')?.getClientRects().length>0 && document.querySelector('#submitProfileEditBtn')?.textContent==='Save profile'",'shared profile form did not render');
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await waitUI("(() => { const fields=document.querySelector('#myProfileEditForm .tm-booking-fields'); return innerWidth===390 && fields.getBoundingClientRect().right<=391 && getComputedStyle(fields).gridTemplateColumns.trim().split(/\\s+/).length===1; })()",'profile fields did not fit the mobile viewport');
  await send('Emulation.clearDeviceMetricsOverride');
  await send('Runtime.evaluate',{expression:"document.querySelector('#profileAddress').value='Synthetic profile address';document.querySelector('#myProfileEditForm').requestSubmit()"});
  await waitUI("document.querySelector('#statusAnnouncer[role=status]')?.textContent==='Profile updated successfully'",'profile form could not save');
  const profile = await request(`${prefix}/myProfile`, 'GET', undefined, cookie);
  assert.equal(profile.status,200);
  assert.equal(JSON.parse(profile.body).user_address,'Synthetic profile address');
  await send('Runtime.evaluate', {expression: "location.hash='/mybookings'"});
  const pager = "Array.from(document.querySelectorAll('.tm-pagination')).find(el=>el.getClientRects().length>0)";
  async function waitForPage(label) {
    for (let i=0;i<120;i++) {
      const result=await send('Runtime.evaluate', {expression:`(${pager})?.textContent.includes('${label}')`,returnByValue:true});
      if (result.result?.value===true) return;
      await delay(100);
    }
    assert.fail(`visible list page did not render: ${label}`);
  }
  await waitForPage('Items 1–100');
  await send('Runtime.evaluate', {expression: "location.hash='/trips'"});
  let tripsRendered=false;
  for(let i=0;i<120;i++){
    const result=await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('[id=\"tripView.itemDiv\"]')).some(el=>el.getClientRects().length>0&&el.textContent.includes('Synthetic trip'))",returnByValue:true});
    if(result.result?.value===true){tripsRendered=true;break;}await delay(100);
  }
  assert(tripsRendered,'trip list did not render in the browser');
  const visibleName="Array.from(document.querySelectorAll('#itemName')).find(el=>el.getClientRects().length>0)";
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('[id=\"tripView.itemDiv\"] button')).find(button=>button.textContent==='Edit'&&button.getClientRects().length>0).click()"});
  let formReady=false;
  for(let i=0;i<120;i++){
    const result=await send('Runtime.evaluate',{expression:`!!(${visibleName}) && Array.from(document.querySelectorAll('#itemTripCostGroupID')).some(el=>el.getClientRects().length>0&&el.options.length>0)`,returnByValue:true});
    if(result.result?.value===true){formReady=true;break;}await delay(100);
  }
  assert(formReady,'trip edit form did not load');
  await waitUI(`(() => {
    const form = (${visibleName}).closest('form');
    const difficulty = form.querySelector('#itemDifficultyID');
    const costGroup = form.querySelector('#itemTripCostGroupID');
    return difficulty.value === '0' && difficulty.selectedOptions[0].textContent === 'Not set' &&
      costGroup.value === '1';
  })()`, 'trip editor did not distinguish unset difficulty from the saved cost group');
  await waitUI("document.querySelector('label[for=tripDescription]')?.textContent === 'Description' && !!document.querySelector('textarea#tripDescription')", 'trip editor has no labelled Description field');
  await send('Runtime.evaluate',{expression:`window.__tmWriteFetch=window.fetch;window.__tmWriteFailures=0;window.fetch=(url,options)=>{if(String(url).includes('/trips/1')&&options?.method==='PUT'){window.__tmWriteFailures++;window.__tmTripDescription=JSON.parse(options.body).description;return Promise.resolve(new Response('synthetic conflict',{status:409}));}return window.__tmWriteFetch(url,options);};(${visibleName}).value='Preserve unsaved trip';document.querySelector('#tripDescription').value='Keep trip description';(${visibleName}).closest('form').dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}));`});
  let writeFailed=false;
  for(let i=0;i<120;i++){
    const result=await send('Runtime.evaluate',{expression:`window.__tmWriteFailures===1&&document.body.textContent.includes('Change failed; please retry.')&&(${visibleName})?.value==='Preserve unsaved trip'&&window.__tmTripDescription==='Keep trip description'&&document.querySelector('#tripDescription')?.value==='Keep trip description'`,returnByValue:true});
    if(result.result?.value===true){writeFailed=true;break;}await delay(100);
  }
  assert(writeFailed,'failed trip write lost the edit form or reported success');
  await send('Runtime.evaluate',{expression:`(${visibleName}).closest('form').dispatchEvent(new Event('submit',{bubbles:true,cancelable:true}));`});
  for(let i=0;i<60;i++){const result=await send('Runtime.evaluate',{expression:'window.__tmWriteFailures',returnByValue:true});if(result.result?.value===2)break;await delay(100);}
  const retries=await send('Runtime.evaluate',{expression:'window.__tmWriteFailures',returnByValue:true});assert.equal(retries.result.value,2,'failed edit was not retryable');
  await send('Runtime.evaluate',{expression:"window.fetch=window.__tmWriteFetch;delete window.__tmWriteFetch"});
  await send('Runtime.evaluate',{expression:"document.querySelector('#trip-questions-1').click()"});
  await waitUI("Array.from(document.querySelector('#trip-questionnaire-revision')?.options||[]).some(option=>option.textContent.startsWith('Synthetic booking questions'))",'trip organizer could not select a published questionnaire');
  await send('Runtime.evaluate',{expression:`(() => {
    const select = document.querySelector('#trip-questionnaire-revision');
    select.value = Array.from(select.options).find(option=>option.textContent.startsWith('Synthetic booking questions')).value;
    select.form.requestSubmit();
  })()`});
  await waitUI("!document.querySelector('#trip-questionnaire-revision')",'trip organizer could not assign the questionnaire');
  // A failed list request must expose a working Retry action.
  await send('Runtime.evaluate',{expression:`window.__tmFetch=window.fetch;let failReport=true;window.fetch=(url,options)=>{if(String(url).includes('/tripsReport')&&failReport){failReport=false;return Promise.resolve(new Response('synthetic unavailable',{status:503}));}return window.__tmFetch(url,options);};`});
  await send('Runtime.evaluate', {expression: "location.hash='/tripsreport'"});
  let retryShown=false;
  for(let i=0;i<120;i++){
    const result=await send('Runtime.evaluate',{expression:"!!document.querySelector('#mainContent .tm-load-error button')",returnByValue:true});
    if(result.result?.value===true){retryShown=true;break;}await delay(100);
  }
  assert(retryShown,'failed report did not offer Retry');
  await send('Runtime.evaluate',{expression:"document.querySelector('#mainContent .tm-load-error button').click()"});
  let reportRendered=false;
  for(let i=0;i<120;i++){
    const result=await send('Runtime.evaluate',{expression:"!!document.querySelector('#mainContent .tm-trip-row')",returnByValue:true});
    if(result.result?.value===true){reportRendered=true;break;}await delay(100);
  }
  assert(reportRendered,'Trip List participant report did not render in the browser');
  await send('Runtime.evaluate',{expression:"const scheduleFilters=Array.from(document.querySelectorAll('.tm-schedule-filters')).find(form=>form.getClientRects().length>0);scheduleFilters.querySelectorAll('select')[1].value='1';scheduleFilters.requestSubmit();"});
  await waitUI("new URLSearchParams(location.search).get('type')==='1' && !!document.querySelector('#trip-book-1:enabled')",'Trip List did not apply the type filter');
  assert(requests.some(url=>url.includes('view=schedule')&&url.includes('month=2026-01')&&url.includes('type=1')),'combined month and type filters were not sent to the API');
  const disclosureIcon=await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('#mainContent span')).some(span=>span.textContent===String.fromCharCode(0x25b6))",returnByValue:true});
  assert.equal(disclosureIcon.result?.value,true,'disclosure arrow rendered as corrupted text');
  assert(!requests.some(url=>url.includes('trip_id=')),'report eagerly fetched participant lists');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('[aria-controls^=trip-details-]')).find(b=>b.getClientRects().length>0).focus()"});
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Enter',code:'Enter',text:'\r',unmodifiedText:'\r',windowsVirtualKeyCode:13});
  await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Enter',code:'Enter',windowsVirtualKeyCode:13});
  await waitUI("document.activeElement.getAttribute('aria-expanded')==='true'",'Trip List keyboard disclosure failed');
  for(let i=0;i<120&&!requests.some(url=>url.includes('trip_id='));i++)await delay(100);
  assert(requests.some(url=>url.includes('trip_id=')&&url.includes('limit=50')),'bounded lazy roster request missing');
  await waitUI("!document.querySelector('[id^=trip-details-] [aria-busy=true]')",'participant page remained busy');
  await send('Runtime.evaluate',{expression:"window.__cancelFetch=window.fetch;window.fetch=(url,options)=>{if(String(url).includes('trip_id=')){return new Promise((resolve,reject)=>{window.__finishRoster=()=>resolve(new Response('[]',{headers:{'Content-Type':'application/json'}}));window.__rosterSignal=options.signal;options.signal.addEventListener('abort',()=>{window.__rosterAborted=true;reject(new DOMException('Cancelled','AbortError'));},{once:true});});}return window.__cancelFetch(url,options);};const toggle=Array.from(document.querySelectorAll('[aria-controls^=trip-details-]')).find(b=>b.getClientRects().length>0);toggle.click();toggle.click();"});
  await waitUI("!!window.__rosterSignal",'delayed participant request did not start');
  await send('Runtime.evaluate',{expression:"location.hash='/mybookings'"});
  await waitUI("window.__rosterAborted===true",'leaving Trip List did not abort its participant request');
  await send('Runtime.evaluate',{expression:"window.__finishRoster();window.fetch=window.__cancelFetch;delete window.__cancelFetch"});
  await send('Runtime.evaluate',{expression:"window.fetch=window.__tmFetch;delete window.__tmFetch"});
  await send('Runtime.evaluate', {expression: "location.hash='/mybookings'"});
  await waitForPage('Items 1–100');
  await send('Runtime.evaluate', {expression:`Array.from((${pager}).querySelectorAll('button')).find(button=>button.textContent==='Next').click()`});
  await waitForPage('Items 101–106');
  await send('Runtime.evaluate', {expression:`Array.from((${pager}).querySelectorAll('button')).find(button=>button.textContent==='Previous').click()`});
  await waitForPage('Items 1–100');
  assert(requests.some(url => url.startsWith(`${origin}${prefix}/auth/menuUser`)), 'frontend did not use its current origin/prefix');
  assert(!requests.some(url => url.includes('localhost:8086')), 'frontend retained a compiled localhost URL');
  await send('Runtime.evaluate',{expression:"location.hash='/tripsreport'"});
  await waitUI("document.querySelector('#trip-book-1')?.disabled===false",'Trip List booking action did not appear');
  await send('Runtime.evaluate',{expression:"document.querySelector('#trip-book-1').click()"});
  await waitUI("!!document.querySelector('#trip-details-1 form #itemVoucherCode') && !document.querySelector('#trip-details-1 form #itemBookingPrice')",'Trip List booking form did not offer an optional voucher with a calculated price');
  await send('Runtime.evaluate',{expression:"location.hash='/mybookings'"});
  await waitForPage('Items 1–100');
  const visibleScheduleFilters = "Array.from(document.querySelectorAll('.tm-schedule-filters')).find(form=>form.getClientRects().length>0)";
  await waitUI(`(${visibleScheduleFilters})?.querySelector('select')?.value==='past'`,'My Bookings did not default to past trips');
  await send('Runtime.evaluate',{expression:`(() => { const form = ${visibleScheduleFilters}; form.querySelector('select').value='upcoming'; form.querySelector('select').dispatchEvent(new Event('change')); form.requestSubmit(); })()`});
  await waitUI("document.querySelector('[id=\"myBookingsView.itemListDiv\"]')?.textContent.includes('No bookings match these filters.')",'upcoming filter did not update the booking list');
  await send('Runtime.evaluate',{expression:`(() => { const form = ${visibleScheduleFilters}; form.querySelector('select').value='past'; form.querySelector('select').dispatchEvent(new Event('change')); form.requestSubmit(); })()`});
  await waitForPage('Items 1–100');
  assert(requests.some(url=>url.includes('/myBookings?') && url.includes('month=past') && url.includes('view=schedule')), 'My Bookings did not send the past filter');
  const memberBooking = "Array.from(document.querySelectorAll('#mainContent .tm-booking-card')).find(row=>row.querySelector('.tm-booking-notes')?.textContent.includes('Member booking') && !row.querySelector('.tm-booking-notes')?.textContent.includes('Other booking'))";
  const myBookingStep = "document.querySelector('#mainContent [id=\"myBookingsView.itemEditDiv\"]')";
  const createBooking = "Array.from(document.querySelectorAll('#mainContent button')).find(button=>button.textContent==='Create Booking')";
  await send('Runtime.evaluate',{expression:"window.__tripFetch=window.fetch;window.fetch=(url,options)=>{if(new URL(url,location.href).pathname.endsWith('/myBookings/trips')&&!window.__retryTrips){return new Promise(resolve=>{window.__failTrips=()=>{window.__retryTrips=true;resolve(new Response('Unavailable',{status:503}));};});}return window.__tripFetch(url,options);};"});
  await send('Runtime.evaluate',{expression:`(${createBooking}).click()`});
  await waitUI(`!!window.__failTrips && (${myBookingStep})?.textContent.includes('Loading trips') && !(${myBookingStep})?.querySelector('select')`,'booking form opened before trips loaded');
  await send('Runtime.evaluate',{expression:"window.__failTrips()"});
  await waitUI(`(${myBookingStep})?.querySelector('.tm-load-error button')?.textContent==='Retry'`,'trip load failure did not show a retry');
  await send('Runtime.evaluate',{expression:`(${myBookingStep}).querySelector('.tm-load-error button').click()`});
  await waitUI(`(${myBookingStep})?.querySelector('#itemTripID')?.options.length>0`,'retry did not populate the Trip dropdown');
  await send('Runtime.evaluate',{expression:`window.fetch=window.__tripFetch;Array.from((${myBookingStep}).querySelectorAll('button')).find(button=>button.textContent==='Cancel').click()`});
  await waitUI(`!!(${memberBooking})?.querySelector('button')`,'voucher booking did not render');
  await send('Runtime.evaluate',{expression:`Array.from((${memberBooking}).querySelectorAll('button')).find(button=>button.textContent==='Continue booking').click()`});
  await send('Runtime.evaluate',{expression:`Array.from((${myBookingStep}).querySelectorAll('button')).find(button=>button.textContent==='Continue to review').click()`});
  await waitUI(`(${myBookingStep})?.textContent.includes('SMOKE-FREE') && (${myBookingStep})?.textContent.includes('NZ$0.00')`,'review did not apply the saved voucher');
  const returnToBookings = "Array.from(document.querySelectorAll('#mainContent button')).find(button=>button.textContent==='Back to My Bookings' && !button.hidden)";
  await send('Runtime.evaluate',{expression:`(${returnToBookings}).click()`});
  const resumeMemberBooking = `Array.from((${memberBooking})?.querySelectorAll('button')||[]).find(button=>button.textContent==='Continue booking' && !button.disabled && button.getClientRects().length>0)`;
  await waitUI(`!!(${resumeMemberBooking})`,'return to My Bookings did not preserve the saved draft');
  await send('Runtime.evaluate',{expression:`(${resumeMemberBooking}).click(); Array.from((${myBookingStep}).querySelectorAll('button')).find(button=>button.textContent==='Back to booking details').click()`});
  await waitUI(`(${myBookingStep})?.querySelector('#itemTripID')?.selectedOptions[0]?.textContent.includes('Synthetic trip')`,'Back did not restore the saved trip');
  await send('Runtime.evaluate',{expression:`(${returnToBookings}).click()`});
  await waitUI(`!!(${resumeMemberBooking})`,'return from booking details did not restore the list');
  await send('Runtime.evaluate',{expression:`(${resumeMemberBooking}).click(); Array.from((${myBookingStep}).querySelectorAll('button')).find(button=>button.textContent==='Continue to review').click()`});
  await waitUI(`(${myBookingStep})?.textContent.includes('NZ$0.00')`,'review did not reload after returning to My Bookings');
  await send('Runtime.evaluate',{expression:`Array.from((${myBookingStep}).querySelectorAll('button')).find(button=>button.textContent==='Confirm booking').click()`});
  await waitUI(`(${memberBooking})?.querySelector('.tm-booking-status')?.textContent==='Confirmed'`,'zero-total booking was not confirmed');
  await waitUI(`(${memberBooking})?.querySelector('.tm-booking-cost')?.textContent.includes('NZ$0.00')`,'confirmed booking did not show its final total');
  await waitUI(`Array.from((${memberBooking})?.querySelectorAll('button')||[]).map(button=>button.textContent).join(',')==='View People'`,'confirmed booking still offered draft actions');
  await send('Runtime.evaluate',{expression:`(${memberBooking}).querySelector('summary .tm-booking-title').click()`});
  await waitUI(`(${memberBooking})?.querySelector('details')?.open`,'confirmed booking details did not open');
  await send('Runtime.evaluate',{expression:`(${memberBooking}).querySelector('.tm-booking-actions button').click()`});
  await waitUI(`(${memberBooking})?.querySelector('details[open] .tm-booking-participant')?.getClientRects().length>0`,'confirmed booking did not reveal its participants');
  await waitUI("document.querySelector('#statusAnnouncer[role=status]')?.textContent==='Booking confirmed.'",'booking result was not announced');
  assert(requests.some(url=>url.endsWith('/bookings/checkout/confirm/1')), 'zero-total confirmation request missing');
  assert(!requests.some(url=>url.includes('/bookings/checkout/create/')), 'zero-total booking opened Stripe checkout');
  const tripBooking = "document.querySelector('#trip-details-1 [id=\"bookingView.itemEditDiv\"]')";
  const bookingButton = (label) => `Array.from((${tripBooking})?.querySelectorAll('button')||[]).find(button=>button.textContent===${JSON.stringify(label)})`;
  async function clickBooking(label) {
    const button = bookingButton(label);
    await waitUI(`!!(${button}) && !(${button}).disabled`,`booking action missing: ${label}`);
    await send('Runtime.evaluate',{expression:`(${button}).click()`});
  }
  await send('Runtime.evaluate',{expression:"window.__previousTripBook=document.querySelector('#trip-book-1');location.hash='/tripsreport'"});
  await waitUI("document.querySelector('#pageTitle')?.textContent==='Trip List' && document.querySelector('#trip-book-1')?.getClientRects().length>0 && !document.querySelector('#trip-book-1').disabled && document.querySelector('#trip-book-1')!==window.__previousTripBook && !document.querySelector('#trip-book-1').closest('[aria-busy=true]')",'Trip List booking action did not reappear');
  await send('Runtime.evaluate',{expression:"document.querySelector('#trip-book-1').click()"});
  await waitUI(`(${tripBooking})?.querySelector('#itemNotes')?.getClientRects().length>0`,'new booking details did not appear');
  await clickBooking('Save and continue');
  await waitUI(`(${tripBooking})?.textContent.includes('Step 2 of 4')`,'saving did not advance to people');
  await clickBooking('Add person');
  const personInput = `(${tripBooking}).querySelector('#itemPerson')`;
  await waitUI(`!!${personInput}`,'participant questionnaire did not load');
  await waitUI(`Array.from(${personInput}.form.querySelector('.tm-participant-group select').options)
    .map(option => option.textContent).join('|') === 'Select membership|Affiliated member|Non-member|TTC member'`,
    'membership options were out of order');
  await waitUI(`(${tripBooking}).querySelector('.tm-booking-context')?.textContent.includes('Synthetic trip')`,'trip context was lost in the people step');
  await waitUI(`(${tripBooking}).textContent.includes('What equipment do you need?')`,'published question did not appear on participant form');
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await waitUI(`(() => {
    const form = ${personInput}.closest('form');
    const grid = form.querySelector('.tm-booking-fields');
    return getComputedStyle(grid).gridTemplateColumns.trim().split(/\\s+/).length === 1
      && form.getBoundingClientRect().right <= innerWidth + 1;
  })()`,'participant fields did not fit the mobile viewport');
  await send('Emulation.clearDeviceMetricsOverride');
  const typePerson = value => send('Runtime.evaluate',{expression:`(() => { const input = ${personInput}; input.focus(); input.value = ${JSON.stringify(value)}; input.dispatchEvent(new Event('input', {bubbles:true})); })()`});
  const selectPerson = async (name = 'Other Member') => {
    await waitUI(`(${tripBooking}).querySelector('#itemPerson-matches [role=option]')?.textContent.includes(${JSON.stringify(name)})`,'typing did not find a participant');
    for (const key of ['ArrowDown', 'Enter']) {
      await send('Input.dispatchKeyEvent',{type:'keyDown',key});
      await send('Input.dispatchKeyEvent',{type:'keyUp',key});
    }
    await waitUI(`${personInput}.value.includes(${JSON.stringify(name)}) && ${personInput}.getAttribute('aria-expanded')==='false' && ${personInput}.validity.valid`,'keyboard did not select the participant');
  };
  await typePerson('Other Member');
  await selectPerson();
  await waitUI(`(() => {
    const form = ${personInput}.form;
    const number = form.querySelector('input[readonly]');
    return form.querySelector('.tm-participant-group input').value === 'Other Member'
      && form.querySelector('.tm-participant-group select').value === 'member' && number?.value === ${JSON.stringify(memberCode)};
  })()`,'participant identity and read-only membership number did not populate');
  await typePerson('Other Mem');
  await waitUI(`!${personInput}.validity.valid`,'editing the name left the previous selection valid');
  await selectPerson();
  const fillParticipant = name => send('Runtime.evaluate',{expression:`(() => {
    const form = ${personInput}.closest('form');
    const values = [${JSON.stringify(name)}, '0200000000', 'Synthetic address', 'None', 'Test Contact', '0200000001'];
    const fields = Array.from(form.querySelectorAll('.tm-participant-group')).slice(0, 2)
      .flatMap(group => Array.from(group.querySelectorAll('.tm-participant-field input:not([readonly]), .tm-participant-field textarea')));
    fields.forEach((field, i) => field.value = values[i]);
    const [membership, needsTransport, offersTransport] = form.querySelectorAll('.tm-participant-field select');
    membership.value = 'member';
    needsTransport.value = 'no';
    offersTransport.value = 'yes';
  })()`});
  await fillParticipant('Other Member');
  await clickBooking('Save participant');
  await waitUI(`(${tripBooking})?.textContent.includes('Other Member') && !(${tripBooking}).querySelector('#itemPerson')`,'participant was not saved');
  await clickBooking('Add another person');
  await waitUI(`!!${personInput}`,'second participant form did not load');
  await typePerson('Smoke Member');
  await selectPerson('Smoke Member');
  await fillParticipant('Smoke Member');
  await clickBooking('Save participant');
  await waitUI(`(${tripBooking}).querySelectorAll('.tm-booking-participant').length === 2 && !${personInput}`,'second participant was not saved');
  await clickBooking('Back to booking details');
  await waitUI(`(${tripBooking}).querySelector('#itemNotes')?.value===''`,'Back did not restore the booking with blank notes');
  await clickBooking('Save and continue');
  await clickBooking('Continue to review');
  await waitUI(`(${tripBooking})?.textContent.includes('Step 3 of 4') && (${tripBooking})?.textContent.includes('Other Member') && (${tripBooking})?.textContent.includes('Smoke Member')`,'review did not show both saved participants');
  await clickBooking('Back to people');
  await clickBooking('Continue to review');
  await clickBooking('Continue to payment');
  await waitUI(`(${tripBooking})?.textContent.includes('Step 4 of 4')`,'payment step did not appear');
  await clickBooking('Back to review');
  await clickBooking('Continue to payment');
  await clickBooking('Pay for booking');
  await waitUI(`!!(${bookingButton('Back to review')}) && !(${bookingButton('Back to review')}).disabled`,'checkout failure did not offer navigation back to review');
  assert(requests.some(url=>url.endsWith('/bookings/checkout/create/108')), 'payment was not requested for the saved booking');
  assert.equal(exceptions.length, 0, 'browser runtime exception');
  await send('Runtime.evaluate',{expression:"location.hash='/triptype'"});
await waitUI("Array.from(document.querySelectorAll('[id=\"tripTypeView.itemDiv\"]')).some(e=>e.getClientRects().length>0)",'read-only catalog did not render');
const readonly=await send('Runtime.evaluate',{expression:"!Array.from(document.querySelectorAll('[id=\"tripTypeView.itemListDiv\"] [data-tm-action]')).some(b=>b.getClientRects().length>0)",returnByValue:true});assert.equal(readonly.result.value,true,'read-only user sees write actions');
  const hikePeople = await request(`${prefix}/booking-v2/trips/1/people?q=Other%20Member`, 'GET', undefined, cookie);
  assert.equal(hikePeople.status, 200);
  assert.deepEqual(JSON.parse(hikePeople.body), [{id: 2, name: 'Other Member'}]);
  const groupAttendance = await request(`${prefix}/booking-v2/trips/1/attendance`, 'POST', {participant_ids: [1, 2]}, cookie);
  assert.equal(groupAttendance.status, 204);
  const approvalRequest = await request(`${prefix}/booking-v2/trips/2/quote`, 'POST', {variant_id: 1}, cookie);
  assert.equal(approvalRequest.status, 201, 'attendance request could not be submitted');
  const pendingEntry = JSON.parse(approvalRequest.body);
  assert.equal(pendingEntry.status, 'awaiting_approval');
  assert.equal((await request(`${prefix}/booking-v2/reservations/${pendingEntry.id}`, 'POST', undefined, cookie)).status, 409);
const legacyLogout=await request(`${prefix}/auth/logout/`,'GET',undefined,cookie);
  assert.equal(legacyLogout.status,405,'GET logout still mutates session state');
  assert.equal((await request(`${prefix}/bookings`,'GET',undefined,cookie)).status,200,'GET logout revoked the session');
  const logout=await request(`${prefix}/auth/logout/`,'POST',undefined,cookie);
  assert.equal(logout.status,202,'session-owned POST logout failed');
  assert(logout.headers['set-cookie']?.some(value=>value.startsWith('session=;')&&value.includes('Max-Age=0')),'logout did not expire browser cookie');
  assert.equal((await request(`${prefix}/bookings`,'GET',undefined,cookie)).status,401,'revoked session remained valid');
  await send('Page.navigate',{url:`${origin}/#/login-register`});
  await waitUI("document.querySelector('#loginForm.tm-member-form')?.getClientRects().length>0",'styled sign-in form did not render');
  await waitUI("document.querySelector('#loginCodeForm')?.hidden && !document.querySelector('#resetEmail') && document.querySelector('.oauth-btn')?.getClientRects().length>0",'initial login showed actions for a different step');
  await send('Runtime.evaluate',{expression:"document.querySelector('#forgotPassword').click()"});
  await waitUI("document.querySelector('#resetEmail')?.getClientRects().length>0 && document.querySelector('#resetCode')?.closest('form')?.hidden && !document.querySelector('#loginForm')",'password recovery did not open a separate email step');
  await send('Runtime.evaluate',{expression:"document.querySelector('#backFromRecovery').click()"});
  await waitUI("document.querySelector('#loginForm')?.getClientRects().length>0 && document.activeElement.id==='loginUsername'",'returning from recovery did not restore sign-in');
  await send('Runtime.evaluate',{expression:`(() => {
    const originalFetch = window.fetch;
    let ageLoads = 0;
    window.registrationRequests = [];
    window.restoreSignupFetch = () => { window.fetch = originalFetch; };
    window.fetch = (url, options) => {
      const path = new URL(url, location.href).pathname;
      const json = (data, status) => Promise.resolve(new Response(JSON.stringify(data), {status, headers:{'Content-Type':'application/json'}}));
      if (path.endsWith('/userAgeGroups') && ++ageLoads === 1) return json({}, 503);
      if (path.endsWith('/auth/register')) {
        const payload = JSON.parse(options.body);
        window.registrationRequests.push([payload.email, payload.user_account_hidden]);
        return json({}, 202);
      }
      if (path.endsWith('/auth/verify-registration')) {
        return JSON.parse(options.body).email === 'updated@example.test' ? json({}, 201) : json({}, 403);
      }
      return originalFetch(url, options);
    };
  })()`});
  await send('Runtime.evaluate',{expression:"document.querySelector('.auth-form a').click()"});
  await waitUI("document.querySelector('#regForm.tm-member-form')?.getClientRects().length>0 && !document.querySelector('#regToken') && document.querySelector('label[for=regAccountHidden]')?.textContent.includes('trip reports')",'styled signup details did not render');
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await waitUI("document.querySelector('#regForm').scrollWidth <= document.querySelector('#regForm').clientWidth",'signup details overflowed the mobile layout');
  await waitUI("document.querySelector('#regAgeGroup-retry')?.getClientRects().length>0",'signup age-group failure did not offer retry');
  await send('Runtime.evaluate',{expression:"document.querySelector('#regAgeGroup-retry').click()"});
  await waitUI("document.querySelector('#regAgeGroup')?.options.length>1 && !document.querySelector('#regAgeGroup').disabled",'signup age-group retry did not populate choices');
  await send('Runtime.evaluate',{expression:`(() => {
    const values = {regUsername:'synthetic-signup',regEmail:'original@example.test',regName:'Signup Test',regPassword:'synthetic-test-password',regBirthDate:'2000-01-01'};
    for (const [id,value] of Object.entries(values)) document.getElementById(id).value = value;
    document.querySelector('#regAgeGroup').selectedIndex = 1;
    document.querySelector('#regAccountHidden').checked = true;
    document.querySelector('#regSubmit').click();
  })()`});
  await waitUI("document.querySelector('#regVerifyForm')?.textContent.includes('original@example.test') && document.querySelector('#regForm').hidden",'signup did not open the code step');
  await waitUI("document.querySelector('#regVerifyForm').scrollWidth <= document.querySelector('#regVerifyForm').clientWidth",'code form overflowed the mobile layout');
  await send('Emulation.clearDeviceMetricsOverride');
  await send('Runtime.evaluate',{expression:"document.querySelector('#regResend').click()"});
  await waitUI("window.registrationRequests.length===2 && document.querySelector('#regVerifyForm').textContent.includes('Another code was sent')",'signup resend did not complete');
  await send('Runtime.evaluate',{expression:"document.querySelector('#regChangeEmail').click(); document.querySelector('#regEmail').value='updated@example.test'; document.querySelector('#regSubmit').click()"});
  await waitUI("document.querySelector('#regVerifyForm')?.textContent.includes('updated@example.test') && window.registrationRequests.every(r=>r[1]===true)",'correcting the email did not preserve signup details');
  await send('Runtime.evaluate',{expression:"document.querySelector('#regToken').value='synthetic-code'; document.querySelector('#verSubmit').click()"});
  await waitUI("document.querySelector('.auth-form').textContent.includes('administrator activates your account') && !document.querySelector('#loginForm')",'signup did not show pending approval');
  await send('Runtime.evaluate',{expression:`(() => {
    window.restoreSignupFetch();
    const originalOpen = window.open;
    window.open = () => null;
    document.querySelector('#regBackToLogin').click();
    document.querySelector('.oauth-btn').click();
    window.open = originalOpen;
  })()`});
  await waitUI("document.querySelector('.oauth-options').textContent.includes('blocked the Google window')",'blocked Google popup did not provide recovery');
  const popup = await send('Page.addScriptToEvaluateOnNewDocument',{source:"if (new URLSearchParams(location.search).has('oauth-register')) Object.defineProperty(window,'opener',{value:{}})"});
  await send('Page.navigate',{url:`${origin}/?oauth-register=true`});
  await waitUI("document.querySelector('.tm-member-popup #registrationForm.tm-member-form')?.getClientRects().length>0 && document.querySelector('#submitBtn')?.textContent==='Complete registration'",'Google completion form did not use the shared layout');
  await send('Page.removeScriptToEvaluateOnNewDocument',{identifier:popup.identifier});
  await send('Page.navigate',{url:`${origin}/?smoke=password#/login-register`});
  await waitUI("document.querySelector('#sendOtp')?.form.id==='loginForm' && document.querySelector('#verifyOtpBtn')?.form.id==='loginCodeForm'",'send and verify should submit separate forms');
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await waitUI("document.querySelector('#loginCodeForm').hidden && document.querySelector('#loginForm').scrollWidth <= document.querySelector('#loginForm').clientWidth",'credential step did not fit on mobile');
  await send('Runtime.evaluate',{expression:`(() => {
    const originalFetch = window.fetch;
    window.fetch = (url, options) => {
      if (String(url).endsWith('/auth/login-password')) {
        const payload = JSON.parse(options.body);
        window.passwordRequestValid = payload.email === 'synthetic@example.test' && payload.user_password === 'synthetic-test-password';
        window.passwordCodeRequests = (window.passwordCodeRequests || 0) + 1;
        return Promise.resolve(new Response('{"status":"otp_sent"}', {status:202}));
      }
      return originalFetch(url, options);
    };
    document.querySelector('#loginUsername').value = 'synthetic@example.test';
    document.querySelector('#loginPassword').value = 'synthetic-test-password';
    document.querySelector('#sendOtp').click();
  })()`});
  await waitUI("window.passwordRequestValid && document.activeElement.id==='loginOtp'",'sending a password sign-in code did not focus verification');
  await waitUI("document.querySelector('#loginForm').hidden && document.querySelector('.oauth-options').hidden && document.querySelector('#loginCodeForm').scrollWidth <= document.querySelector('#loginCodeForm').clientWidth",'verification did not replace the credentials on mobile');
  await send('Runtime.evaluate',{expression:"document.querySelector('#resendLoginCode').click()"});
  await waitUI("window.passwordCodeRequests===2 && document.activeElement.id==='loginOtp' && !document.querySelector('#verifyOtpBtn').disabled",'resend did not return to verification');
  await send('Runtime.evaluate',{expression:"document.querySelector('#backFromLoginCode').click()"});
  await waitUI("document.querySelector('#loginUsername').value==='synthetic@example.test' && document.querySelector('#loginPassword').value==='' && document.querySelector('#loginCodeForm').hidden",'back did not restore only the login identifier');
  await send('Emulation.clearDeviceMetricsOverride');
  await send('Runtime.evaluate',{expression:"document.querySelector('#loginPassword').value='synthetic-test-password'; document.querySelector('#sendOtp').click()"});
  await waitUI("window.passwordCodeRequests===3 && document.activeElement.id==='loginOtp'",'re-entering credentials did not reopen verification');
  await send('Runtime.evaluate',{expression:"document.querySelector('#loginOtp').value='synthetic-password-otp'; document.querySelector('#verifyOtpBtn').click()"});
  await waitUI("document.querySelector('#userDisplay')?.textContent.includes('Smoke Member')",'password code did not establish a browser session');
  await send('Page.navigate',{url:`${origin}/?smoke=google#/login-register`});
  await waitUI("document.querySelector('#userDisplay')?.textContent.includes('Smoke Member')",'password session did not survive reload');
  await send('Network.deleteCookies',{name:'session',url:origin});
  await send('Page.navigate',{url:`${origin}/?smoke=google-popup#/login-register`});
  await waitUI("document.querySelector('.oauth-btn')?.getClientRects().length>0",'Google launcher did not render');
  await send('Runtime.evaluate',{userGesture:true,expression:`(() => {
    const originalFetch = window.fetch;
    window.fetch = (url, options) => String(url).endsWith('/auth/menuUser/')
      ? Promise.resolve(new Response('{"user_id":1,"name":"Synthetic Google Member"}',{status:200}))
      : originalFetch(url, options);
    const originalOpen = window.open;
    window.open = () => {
      const popup = originalOpen.call(window, 'about:blank', 'synthetic-google');
      setTimeout(() => popup.eval("opener.postMessage({type:'loginComplete',status:'success'},location.origin === 'null' ? opener.location.origin : location.origin); close()"), 100);
      return popup;
    };
    document.querySelector('.oauth-btn').click();
    window.open = originalOpen;
  })()`});
  await waitUI("document.querySelector('#userDisplay')?.textContent.includes('Synthetic Google Member')",'Google popup completion did not trigger an asynchronous session check');
  const limitedLogin = await request(`${prefix}/auth/verify-otp`, 'POST', {token: 'synthetic-booking-otp'});
  assert.equal(limitedLogin.status, 200, 'booking member OTP login failed');
  const limitedCookie = sessionCookie(limitedLogin);
  assert.equal((await request(`${prefix}/trips`, 'GET', undefined, limitedCookie)).status, 403);
  assert.equal((await request(`${prefix}/myBookings/trips`)).status, 401);
  const bookingTrips = await request(`${prefix}/myBookings/trips?limit=1`, 'GET', undefined, limitedCookie);
  assert.equal(bookingTrips.status, 200, 'booking member could not load trip choices');
  assert.deepEqual(Object.keys(JSON.parse(bookingTrips.body)[0]).sort(), ['from_date','id','to_date','trip_name']);
  await send('Network.setCookie',{name:'session',value:limitedCookie.slice('session='.length),url:origin,secure:true,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:`${origin}/?smoke=booking-member`});
  await waitUI("document.querySelector('#userDisplay')?.textContent.includes('Other Member')",'booking member UI did not load');
  await send('Runtime.evaluate',{expression:"location.hash='/mybookings'"});
  await waitUI(`!!(${createBooking}) && !(${createBooking}).disabled`,'booking member could not start a booking');
  await send('Runtime.evaluate',{expression:`(${createBooking}).click()`});
  await waitUI(`(${myBookingStep})?.querySelector('#itemTripID')?.selectedOptions[0]?.textContent.includes('Synthetic trip')`,'booking member could not select a trip');
  await send('Runtime.evaluate',{expression:`(${myBookingStep}).querySelector('#submitEditBtn').click()`});
  await waitUI(`(${myBookingStep})?.textContent.includes('Step 2 of 4')`,'booking member could not save the booking');
  const adminLogin=await request(`${prefix}/auth/verify-otp`,'POST',{token:'synthetic-admin-otp'});
  assert.equal(adminLogin.status,200);
  const adminCookie=sessionCookie(adminLogin);
  const approvals = await request(`${prefix}/booking-v2/organiser/2/approvals`, 'GET', undefined, adminCookie);
  assert.equal(approvals.status, 200, 'leader approval queue could not be loaded');
  assert.deepEqual(JSON.parse(approvals.body).map(row=>row.id), [pendingEntry.id]);
  assert.equal((await request(`${prefix}/booking-v2/organiser/2/approvals/${pendingEntry.id}`, 'POST', {approve: true}, adminCookie)).status, 204);
  const approvalRoster = await request(`${prefix}/booking-v2/organiser/2/roster`, 'GET', undefined, adminCookie);
  assert.equal(approvalRoster.status, 200);
  assert.equal(JSON.parse(approvalRoster.body).length, 1, 'approved attendee did not appear on the roster');
  const openPayments = await request(`${prefix}/booking-v2/finance/open-checkouts`, 'GET', undefined, adminCookie);
  assert.equal(openPayments.status, 200);
  assert.deepEqual(JSON.parse(openPayments.body), []);
  const groupRoster = await request(`${prefix}/booking-v2/organiser/1/roster`, 'GET', undefined, adminCookie);
  assert.equal(groupRoster.status, 200);
  assert.equal(JSON.parse(groupRoster.body).length, 2, 'additional participant was not recorded');
  const newHike = await request(`${prefix}/booking-v2/organiser`, 'POST', {
    title: 'Organiser test hike',
    date: JSON.parse(newTrips.body)[0].date,
    end_date: JSON.parse(newTrips.body)[0].end_date,
    requirements: 'Bring a rain jacket',
  }, adminCookie);
  assert.equal(newHike.status, 201, 'organiser could not publish a free hike');
  const inventoryPath = `${prefix}/booking-v2/inventory`;
  assert.equal((await request(inventoryPath, 'GET', undefined, limitedCookie)).status, 403);
  assert.equal((await request(`${inventoryPath}/pricing?category=1`, 'GET', undefined, limitedCookie)).status, 403);
  const categoriesPath = `${inventoryPath}/categories`;
  assert.equal((await request(categoriesPath, 'POST', {kind:'lodge',name:'Cabins'}, limitedCookie)).status, 403);
  const cabinCategory = await request(categoriesPath, 'POST', {kind:'lodge',name:'Cabins'}, adminCookie);
  assert.equal(cabinCategory.status, 201);
  const cabin = await request(inventoryPath, 'POST', {
    kind:'lodge', category_id:JSON.parse(cabinCategory.body).id, name:'Smoke cabin', units:6, location:'Upper valley'
  }, adminCookie);
  assert.equal(cabin.status, 201);
  const cabinRecord = JSON.parse(cabin.body);
  assert.equal((await request(`${inventoryPath}/${cabinRecord.id}/variants`, 'POST', {
    name:'Incomplete price', sku:'SMOKE-INCOMPLETE', charging_unit:'night', initial_price:{draft:true}
  }, adminCookie)).status, 400, 'an incomplete initial price was treated as a zero-dollar rate');
  const cabinVariant = await request(`${inventoryPath}/${cabinRecord.id}/variants`, 'POST', {
    name:'Nightly rate',charging_unit:'night'
  }, adminCookie);
  assert.equal(cabinVariant.status, 201);
  assert.equal((await request(`${inventoryPath}/${cabinRecord.id}`, 'POST', {
    name:cabinRecord.name,location:'Lower valley',version:cabinRecord.version,retired:false
  }, adminCookie)).status, 204);
  assert.equal((await request(`${inventoryPath}/${cabinRecord.id}`, 'POST', {
    name:cabinRecord.name,location:'Stale valley',version:cabinRecord.version,retired:false
  }, adminCookie)).status, 409);
  const lodge = await request(inventoryPath, 'POST', {kind: 'lodge', name: 'Smoke lodge', units: 4}, adminCookie);
  assert.equal(lodge.status, 201, 'inventory administrator could not register lodge stock');
  const allocationsPath = `${inventoryPath}/${JSON.parse(lodge.body).id}/allocations`;
  const dates = {arrival: JSON.parse(newTrips.body)[0].date, departure: JSON.parse(newTrips.body)[0].end_date};
  const wholeLodge = await request(allocationsPath, 'POST', {trip_id: 1, beds: 4, ...dates}, adminCookie);
  assert.equal(wholeLodge.status, 201);
  const overbooked = await request(allocationsPath, 'POST', {trip_id: JSON.parse(newHike.body).id, beds: 1, ...dates}, adminCookie);
  assert.equal(overbooked.status, 409, 'overlapping allocation exceeded the lodge stock');
  const groupsPath = `${prefix}/securityGroup`;
  const createdGroup = await request(groupsPath, 'POST', {name: 'Smoke concurrency group'}, adminCookie);
  assert.equal(createdGroup.status, 201, 'security group creation failed');
  const groupPath = `${groupsPath}/${JSON.parse(createdGroup.body)}`;
  const originalGroup = JSON.parse((await request(groupPath, 'GET', undefined, adminCookie)).body)[0];
  assert(originalGroup.version > 0, 'security group response omitted its version');
  const updatedGroup = await request(groupPath, 'PUT', {name: 'Updated smoke group', version: originalGroup.version}, adminCookie);
  assert.equal(updatedGroup.status, 200, 'current security group edit failed');
  assert(JSON.parse(updatedGroup.body).version > originalGroup.version, 'security group version did not advance');
  for (const payload of [{name: 'Missing version'}, {name: 'Stale version', version: originalGroup.version}]) {
    const conflict = await request(groupPath, 'PUT', payload, adminCookie);
    assert.equal(conflict.status, 409, 'security group edit should conflict');
    assert.equal(JSON.parse(conflict.body).error.code, 'stale_record');
  }
  await send('Network.setCookie',{name:'session',value:adminCookie.slice('session='.length),url:origin,secure:true,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:`${origin}/`});
  async function waitUI(expression,message){for(let i=0;i<120;i++){const value=await send('Runtime.evaluate',{expression,returnByValue:true});if(value.result?.value===true)return;await delay(100);}const diagnostic=await send('Runtime.evaluate',{expression:"JSON.stringify({active:document.activeElement.outerHTML,disclosures:Array.from(document.querySelectorAll('.tm-disclosure')).map(e=>({html:e.outerHTML,visible:!!e.getClientRects().length,disabled:e.disabled})),writes:window.__accountWrites,invalid:Array.from(document.querySelectorAll('input,select,textarea')).filter(e=>e.getClientRects().length&&!e.validity.valid).map(e=>({id:e.id,message:e.validationMessage})),feedback:Array.from(document.querySelectorAll('.tm-feedback')).map(e=>e.textContent)})",returnByValue:true});assert.fail(message+' '+diagnostic.result?.value+' exceptions='+exceptions.join(',')+' console='+browserConsole.slice(-24).join(' | '));}
  await waitUI("document.querySelector('#userDisplay')?.textContent.includes('Smoke Administrator')",'admin UI did not load');
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2pricing'"});
  const pricingFilter = "Array.from(document.querySelectorAll('label')).find(e=>e.getClientRects().length&&e.textContent.startsWith('Category '))?.querySelector('select')";
  await waitUI(`Array.from((${pricingFilter})?.options??[]).some(o=>o.textContent==='Cabins')`,'pricing category missing');
  await send('Runtime.evaluate',{expression:`(() => {const filter=(${pricingFilter}); filter.value=Array.from(filter.options).find(o=>o.textContent==='Cabins').value; filter.dispatchEvent(new Event('change',{bubbles:true}));})()`});
  const cabinRow = "Array.from(document.querySelectorAll('.tm-admin-record')).find(e=>e.getClientRects().length&&e.textContent.includes('Smoke cabin'))";
  await waitUI(`(${cabinRow})?.textContent.includes('No price set')===true`,'unpriced cabin missing from the list');
  await send('Runtime.evaluate',{expression:`Array.from((${cabinRow}).querySelectorAll('button')).find(b=>b.textContent==='Set price').click()`});
  const rateDate = new Date(Date.now()-2*86400000).toISOString().slice(0,10);
  await send('Runtime.evaluate',{expression:`(() => {const form=(${cabinRow}).querySelector('form'); form.querySelector('input[type=date]').value='${rateDate}'; form.querySelector('input[inputmode=decimal]').value='35.50'; form.requestSubmit();})()`});
  await waitUI(`(${cabinRow})?.textContent.includes('NZ$35.50 per night')===true`,'published price missing from the pricing list');
  await send('Runtime.evaluate',{expression:`Array.from((${cabinRow}).querySelectorAll('button')).find(b=>b.textContent==='Publish new rate').click()`});
  await send('Runtime.evaluate',{expression:`(() => {const form=(${cabinRow}).querySelector('form'); form.querySelector('input[type=date]').value='${rateDate}';form.querySelector('input[inputmode=decimal]').value='99.99';form.requestSubmit();})()`});
  await waitUI(`(() => {const form=(${cabinRow})?.querySelector('form');return form?.textContent.includes('already in use')&&form.querySelector('input[inputmode=decimal]').value==='99.99'&&form.querySelector('input[type=date]').value==='${rateDate}';})()`,'rejected price did not retain its amount, date and error');
  const scheduledDate = new Date(Date.now()+90*86400000).toISOString().slice(0,10);
  await send('Runtime.evaluate',{expression:`(() => {const form=(${cabinRow}).querySelector('form');form.querySelector('input[type=date]').value='${scheduledDate}';form.requestSubmit();})()`});
  await waitUI(`Array.from(document.querySelectorAll('[role=status]')).some(p=>p.textContent.includes('Price published')&&p.textContent.includes('${scheduledDate}')&&p.textContent.includes('NZ$99.99'))`,'scheduled price was not confirmed in the pricing view');
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await waitUI(`(() => {const row=(${cabinRow});return !!row&&innerWidth===390&&row.getBoundingClientRect().right<=391&&row.scrollWidth<=row.clientWidth+1;})()`,'pricing row overflowed the mobile layout');
  await send('Emulation.clearDeviceMetricsOverride');
  const pricingMember = await request(`${prefix}/auth/verify-otp`, 'POST', {token:'synthetic-pricing-member-otp'});
  assert.equal(pricingMember.status, 200);
  const pricingCookie = sessionCookie(pricingMember);
  await send('Network.setCookie',{name:'session',value:pricingCookie.slice('session='.length),url:origin,secure:true,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:`${origin}/?smoke=member#/bookingv2`});
  const bookingCategory = "Array.from(document.querySelectorAll('label')).find(e=>e.getClientRects().length&&e.textContent.startsWith('What would you like to book?'))?.querySelector('select')";
  await waitUI(`Array.from((${bookingCategory})?.options??[]).some(o=>o.textContent==='Cabins')`,'configured category missing from member booking');
  await send('Runtime.evaluate',{expression:`(() => {const select=(${bookingCategory}); select.value=Array.from(select.options).find(o=>o.textContent==='Cabins').value; select.dispatchEvent(new Event('change',{bubbles:true}));})()`});
  await waitUI(`(${stockChoice})?.options[1]?.textContent.includes('Lower valley · 6 beds')===true`,'accommodation location and bed capacity missing');
  const stayEnd = new Date(Date.parse(dates.arrival)+2*86400000).toISOString().slice(0,10);
  await send('Runtime.evaluate',{expression:`(() => {const stock=(${stockChoice});const [arrival,departure]=stock.form.querySelectorAll('input[type=date]');arrival.value='${dates.arrival}';departure.value='${stayEnd}';stock.selectedIndex=1;stock.dispatchEvent(new Event('change',{bubbles:true}));})()`});
  await waitUI(`(${variantChoice})?.options[1]?.textContent.includes('NZ$35.50 per night')===true`,'member did not see the published nightly rate');
  await send('Runtime.evaluate',{expression:`(() => {const variant=(${variantChoice}); variant.selectedIndex=1; variant.form.requestSubmit();})()`});
  await waitUI("Array.from(document.querySelectorAll('article')).some(row=>row.getClientRects().length&&row.textContent.includes('Smoke cabin')&&row.textContent.includes('Total NZ$71.00'))",'member did not see the two-night total before payment');
  await waitUI("Array.from(document.querySelectorAll('.tm-card.tm-booking-card .tm-booking-summary')).some(summary=>summary.getClientRects().length&&summary.querySelector('.tm-booking-cost')?.textContent==='Total NZ$71.00'&&summary.querySelector('.tm-booking-status')?.textContent==='Price review')",'booking summary did not use the shared card layout');
  await send('Network.setCookie',{name:'session',value:adminCookie.slice('session='.length),url:origin,secure:true,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:`${origin}/`});
  await waitUI("document.querySelector('#userDisplay')?.textContent.includes('Smoke Administrator')",'admin session did not reload after pricing checks');
  const seasonPath = `${prefix}/seasons`;
  const seasonCreated = await request(seasonPath,'POST',{season:'Smoke seasonal dates'},adminCookie);
  assert.equal(seasonCreated.status,201);
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2inventory'"});
  const inventoryRow = "Array.from(document.querySelectorAll('article.tm-admin-record')).find(row=>row.getClientRects().length&&row.textContent.includes('Smoke cabin'))";
  await waitUI(`!!(${inventoryRow})?.querySelector('.tm-admin-record-actions .btn')`,'inventory did not use the shared administration row');
  await send('Runtime.evaluate',{expression:`(${inventoryRow}).querySelector('.tm-admin-record-actions button').click()`});
  await waitUI(`(${inventoryRow})?.querySelector('.tm-admin-inline-edit input[maxlength="300"]')?.value==='Lower valley'`,'the inventory editor did not open under its record');
  await waitUI(`(() => {const field=(${inventoryRow})?.querySelector('.tm-admin-inline-edit label');return !!field&&getComputedStyle(field).gridColumnStart==='auto';})()`,'inventory fields did not use the shared administration grid');
  await send('Runtime.evaluate',{expression:`(${inventoryRow}).querySelector('.tm-admin-record-actions button').click()`});
  await waitUI(`!(${inventoryRow})?.querySelector('.tm-admin-inline-edit')`,'clicking Edit again did not close the editor');
  await send('Runtime.evaluate',{expression:`(${inventoryRow}).querySelector('.tm-disclosure').click()`});
  await waitUI(`(${inventoryRow})?.querySelector('.tm-record-details dl')?.getClientRects().length>0`,'offering details were not readable from its title');
  await waitUI(`Array.from((${inventoryRow})?.querySelectorAll('button')??[]).some(b=>b.textContent==='Add variant'&&b.getClientRects().length)`,'variant actions did not load');
  await send('Runtime.evaluate',{expression:`Array.from((${inventoryRow}).querySelectorAll('button')).find(b=>b.textContent==='Add variant').click()`});
  const variantEditor = `(${inventoryRow})?.querySelector('.tm-admin-inline-edit form')`;
  await waitUI(`!!(${variantEditor})?.querySelector('summary')`,'variant form did not open');
  await send('Runtime.evaluate',{expression:`Array.from((${variantEditor}).querySelectorAll('summary')).find(s=>s.textContent.endsWith('Build description')).click()`});
  await waitUI(`Array.from((${variantEditor})?.querySelectorAll('option')??[]).some(o=>o.textContent==='Smoke seasonal dates'&&!o.disabled)`,'a season name with no catalogue dates was not selectable');
  await send('Runtime.evaluate',{expression:`(() => {
    const form=(${variantEditor});
    for (const value of ['Smoke seasonal dates','Per night']) {
      const field=Array.from(form.querySelectorAll('select')).find(s=>Array.from(s.options).some(o=>o.textContent===value));
      field.value=Array.from(field.options).find(o=>o.textContent===value).value;
    }
    Array.from(form.querySelectorAll('button')).find(b=>b.textContent==='Use description').click();
  })()`});
  await waitUI(`(${variantEditor})?.querySelector('input')?.value==='Smoke seasonal dates · Per night'`,'the description builder did not use the selected choices');
  await send('Runtime.evaluate',{expression:`Array.from((${variantEditor}).querySelectorAll('summary')).find(s=>s.textContent.endsWith('Seasonal dates')).click()`});
  await waitUI(`(${variantEditor})?.querySelectorAll('input[maxlength="5"]').length===2`,'initial rate dates did not open');
  await send('Runtime.evaluate',{expression:`(() => {
    const form=(${variantEditor});
    form.querySelector('input[maxlength="80"]').value='SMOKE-WINTER-1';
    form.querySelector('input[inputmode=decimal]').value='15.50';
    Array.from(form.querySelectorAll('label')).find(l=>l.textContent.startsWith('Save initial price as draft')).querySelector('input').checked=true;
    const [start,end]=form.querySelectorAll('input[maxlength="5"]');start.value='01/06';end.value='31/08';
    form.requestSubmit();
  })()`});
  const seasonalVariant = "Array.from(document.querySelectorAll('article.tm-admin-record')).find(row=>row.getClientRects().length&&row.querySelector(':scope > .tm-admin-record-header .tm-disclosure')?.textContent.includes('SMOKE-WINTER-1'))";
  await waitUI(`!!(${seasonalVariant})`,'seasonal variant did not register');
  await send('Runtime.evaluate',{expression:`(${seasonalVariant}).querySelector('.tm-disclosure').click()`});
  await waitUI(`(${seasonalVariant})?.querySelector('.tm-record-details')?.textContent.includes('SMOKE-WINTER-1')===true`,'variant SKU was not visible without editing');
  await send('Runtime.evaluate',{expression:`Array.from((${seasonalVariant}).querySelectorAll('button')).find(b=>b.textContent==='Edit variant').click()`});
  await waitUI(`(${seasonalVariant})?.querySelector('.tm-admin-inline-edit form input')?.value==='Smoke seasonal dates · Per night'`,'variant did not open for editing');
  await send('Runtime.evaluate',{expression:`Array.from((${seasonalVariant}).querySelectorAll('.tm-admin-inline-edit summary')).find(s=>s.textContent.endsWith('Build description')).click()`});
  await waitUI(`Array.from((${seasonalVariant})?.querySelectorAll('.tm-admin-inline-edit select')??[]).map(s=>s.selectedOptions[0]?.textContent).join('|')==='Smoke seasonal dates|Skip|Skip|Per night'`,'saved description choices did not reopen in their dropdowns');
  await send('Runtime.evaluate',{expression:`(() => {const input=(${seasonalVariant}).querySelector('.tm-admin-inline-edit form input');input.value='Smoke seasonal variant revised';input.form.requestSubmit();})()`});
  await waitUI(`(${seasonalVariant})?.textContent.includes('Smoke seasonal variant revised')===true`,'variant edit did not persist');
  const rateEditor = `(${seasonalVariant})?.querySelector('.tm-admin-inline-edit form')`;
  await send('Runtime.evaluate',{expression:`Array.from((${seasonalVariant}).querySelectorAll('button')).find(b=>b.textContent==='Manage rates').click()`});
  await waitUI(`!!(${rateEditor})`,'inventory rate form did not open');
  await waitUI(`(${seasonalVariant})?.textContent.includes('NZ$15.50 · Draft · 1 Jun to 31 Aug')===true`,'draft rate or its own date range did not appear');
  await send('Runtime.evaluate',{expression:`Array.from((${seasonalVariant}).querySelectorAll('button')).find(b=>b.textContent==='Manage rates').click()`});
  await waitUI(`!(${rateEditor})`,'clicking Manage rates again did not close the editor');
  await send('Runtime.evaluate',{expression:`Array.from((${seasonalVariant}).querySelectorAll('button')).find(b=>b.textContent==='Manage rates').click()`});
  await waitUI(`Array.from((${seasonalVariant})?.querySelectorAll('button')??[]).some(b=>b.textContent==='Delete draft')`,'draft rate did not reload');
  await send('Runtime.evaluate',{expression:`(() => {const confirm=window.confirm;window.confirm=()=>true;Array.from((${seasonalVariant}).querySelectorAll('button')).find(b=>b.textContent==='Delete draft').click();window.confirm=confirm;})()`});
  await waitUI(`!(${seasonalVariant})?.textContent.includes('NZ$15.50 · Draft')`,'draft rate did not delete');
  await send('Runtime.evaluate',{expression:`(() => {const confirm=window.confirm;window.confirm=()=>true;Array.from((${seasonalVariant}).querySelectorAll('button')).find(b=>b.textContent==='Delete variant').click();window.confirm=confirm;})()`});
  await waitUI(`!(${seasonalVariant})`,'variant did not disappear from the active list');
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2organiser'"});
  const addTripButton = "Array.from(document.querySelectorAll('button')).find(b=>b.getClientRects().length&&b.textContent==='Add trip')";
  await waitUI(`!!(${addTripButton})`,'Trip administration did not open');
  await send('Runtime.evaluate',{expression:`(${addTripButton}).click()`});
  const tripName = "Array.from(document.querySelectorAll('label')).find(label=>label.getClientRects().length&&label.textContent.startsWith('Trip name '))?.querySelector('input')";
  await waitUI(`!!(${tripName})`,'add trip form did not open');
  await waitUI(`(${tripName})?.form.querySelector('input[inputmode=decimal]')?.getClientRects().length>0`,'trip price was hidden behind another choice');
  await send('Runtime.evaluate',{expression:`(() => {
    const title=(${tripName}); const form=title.form; title.value='Smoke trip draft';
    const [start,end]=form.querySelectorAll('input[type=date]'); start.value='${dates.arrival}'; end.value='${dates.departure}';
    form.querySelector('input[inputmode=decimal]').value='12.50';
    Array.from(form.querySelectorAll('button')).find(b=>b.textContent==='Save draft').click();
  })()`});
  const draftRow = "Array.from(document.querySelectorAll('article.tm-admin-record')).find(row=>row.getClientRects().length&&row.textContent.includes('Smoke trip draft'))";
  await waitUI(`(${draftRow})?.textContent.includes('Unpublished')===true`,'trip draft was not saved');
  const draftTrips = await request(`${prefix}/booking-v2/organiser`, 'GET', undefined, adminCookie);
  assert.equal(draftTrips.status,200);
  const draftedTrip = JSON.parse(draftTrips.body).find(t=>t.title==='Smoke trip draft');
  assert(draftedTrip && !draftedTrip.published);
  const activeTrips = async () => JSON.parse((await request(`${prefix}/booking-v2/trips`, 'GET', undefined, pricingCookie)).body);
  assert(!(await activeTrips()).some(t=>t.id===draftedTrip.id),'member could see a draft trip');
  await send('Runtime.evaluate',{expression:`Array.from((${draftRow}).querySelectorAll('button')).find(b=>b.textContent==='Edit trip').click()`});
  await waitUI(`(${tripName})?.value==='Smoke trip draft'`,'existing trip did not load into the editor');
  await waitUI(`(${draftRow})?.querySelector('.tm-admin-inline-edit .form-button-row .btn-primary')?.textContent==='Save changes'`,'trip edit did not use the shared inline layout');
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  await waitUI(`(() => {const row=(${draftRow});const fields=row?.querySelector('.tm-admin-inline-edit .tm-booking-fields');return !!fields&&innerWidth===390&&row.getBoundingClientRect().right<=391&&row.scrollWidth<=row.clientWidth+1&&getComputedStyle(fields).gridTemplateColumns.trim().split(/\\s+/).length===1;})()`,'trip editor overflowed or failed to stack its fields on mobile');
  await send('Emulation.clearDeviceMetricsOverride');
  await send('Runtime.evaluate',{expression:`(() => {const title=(${tripName});title.value='Smoke updated trip';title.form.requestSubmit();})()`});
  const editedRow = draftRow.replace('Smoke trip draft','Smoke updated trip');
  await waitUI(`!!(${editedRow})`,'trip edits did not save');
  await send('Runtime.evaluate',{expression:`Array.from((${editedRow}).querySelectorAll('button')).find(b=>b.textContent==='Publish trip').click()`});
  await waitUI(`Array.from((${editedRow})?.querySelectorAll('button')??[]).some(b=>b.textContent==='Unpublish')`,'trip did not publish');
  assert.equal((await activeTrips()).find(t=>t.id===draftedTrip.id)?.minimum_price_minor,1250,'published trip or its rate missing from the member list');
  await send('Runtime.evaluate',{expression:`Array.from((${editedRow}).querySelectorAll('button')).find(b=>b.textContent==='Manage pricing').click()`});
  await waitUI(`(${editedRow})?.textContent.includes('NZ$12.50')===true`,'initial entry price missing from trip row');
  await send('Runtime.evaluate',{expression:`Array.from((${editedRow}).querySelectorAll('button')).find(b=>b.textContent==='Change rate').click()`});
  await send('Runtime.evaluate',{expression:`(() => {const form=(${editedRow}).querySelector('form'); form.querySelector('input[type=date]').value='${rateDate}'; form.querySelector('input[inputmode=decimal]').value='18.50'; form.requestSubmit();})()`});
  await waitUI(`(${editedRow})?.textContent.includes('NZ$18.50')===true`,'updated price missing from trip row');
  await send('Runtime.evaluate',{expression:`Array.from((${editedRow}).querySelectorAll('button')).find(b=>b.textContent==='Trip inventory').click()`});
  const tripOfferForm = `(${editedRow})?.querySelector('.tm-admin-inline-edit form')`;
  await waitUI(`Array.from((${tripOfferForm})?.querySelector('select')?.options??[]).some(o=>o.value==='${cabinRecord.id}'&&o.textContent==='Smoke cabin')`,'the trip inventory form did not load the cabin item');
  await waitUI(`(${tripOfferForm})?.querySelectorAll('select').length===1`,'the trip editor still asked for variant details');
  await send('Runtime.evaluate',{expression:`(() => {const form=(${tripOfferForm});const item=form.querySelector('select');item.value='${cabinRecord.id}';item.dispatchEvent(new Event('change',{bubbles:true}));form.requestSubmit();})()`});
  await waitUI(`Array.from((${editedRow})?.querySelectorAll('button')??[]).some(b=>b.textContent==='Remove item')`,'the cabin item was not added to the trip');
  assert.equal((await request(`${inventoryPath}/${cabinRecord.id}/variants`, 'POST', {
    name:'Second cabin rate', sku:'SMOKE-LATER', charging_unit:'night', initial_price:{effective_on:rateDate,amount_minor:2800}
  }, adminCookie)).status, 201, 'could not register a variant after attaching the item');
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2'"});
  const pricedTripCard = "Array.from(document.querySelectorAll('article.tm-booking-card')).find(row=>row.getClientRects().length&&row.querySelector('.tm-booking-title')?.textContent==='Smoke updated trip')";
  await waitUI(`(${pricedTripCard})?.querySelector('.tm-booking-cost')?.textContent==='NZ$18.50 per person'`,'price was not shown on the trip card');
  await send('Runtime.evaluate',{expression:`Array.from((${pricedTripCard}).querySelectorAll('summary')).find(s=>s.textContent.includes('Trip inventory')).click()`});
  const findTripInventory = `Array.from((${pricedTripCard})?.querySelectorAll('button')??[]).find(b=>b.textContent==='Find matching variants'&&b.getClientRects().length)`;
  await waitUI(`!!(${findTripInventory})`,'the trip inventory picker did not load');
  await send('Runtime.evaluate',{expression:`(${findTripInventory}).click()`});
  await waitUI(`(${pricedTripCard})?.textContent.includes('Smoke cabin · Nightly rate')===true`,'the offered accommodation variant was not available while booking the trip');
  await waitUI(`(${pricedTripCard})?.textContent.includes('Smoke cabin · Second cabin rate')===true`,'a variant added later did not appear automatically');
  await send('Runtime.evaluate',{expression:`Array.from((${pricedTripCard}).querySelectorAll('button')).find(b=>b.textContent==='Choose variant').click()`});
  await waitUI(`(${pricedTripCard})?.textContent.includes('once the participant’s trip place is confirmed')===true`,'the accommodation choice could not be saved before confirming the trip');
  await send('Runtime.evaluate',{expression:`Array.from((${pricedTripCard}).querySelectorAll('summary')).find(s=>s.textContent.includes('Book trip')).click()`});
  const tripReview = `Array.from((${pricedTripCard})?.querySelectorAll('button')??[]).find(b=>b.textContent==='Review trip price'&&b.getClientRects().length)`;
  await waitUI(`!!(${tripReview})`,'the sole rate could not be reviewed directly');
  await send('Runtime.evaluate',{expression:`(${tripReview}).click()`});
  await waitUI("Array.from(document.querySelectorAll('.tm-booking-cost')).some(e=>e.getClientRects().length&&e.textContent==='Total NZ$18.50')",'server trip quote did not show its total');
  await send('Runtime.evaluate',{expression:"location.hash='/bookingv2organiser'"});
  await waitUI(`!!(${editedRow})`,'published trip did not return to administration');
  await send('Runtime.evaluate',{expression:`Array.from((${editedRow}).querySelectorAll('button')).find(b=>b.textContent==='Unpublish').click()`});
  await waitUI("document.querySelector('dialog[open]')?.textContent.includes('Existing bookings and payments')===true",'unpublish did not explain the effect');
  await send('Runtime.evaluate',{expression:"document.querySelector('dialog[open] button[type=submit]').click()"});
  await waitUI(`(${editedRow})?.textContent.includes('Unpublished')===true`,'trip did not unpublish');
  assert(!(await activeTrips()).some(t=>t.id===draftedTrip.id),'unpublished trip still visible to members');
  await send('Runtime.evaluate',{expression:"location.hash='/'"});
  await waitUI("location.hash==='#/' && document.querySelector('#closeAdminPage').hidden",'Home did not open after trip administration');
  await send('Runtime.evaluate',{expression:"location.hash='/payments'"});
  const addPayment="Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Add Payment Record'&&b.getClientRects().length>0&&!b.disabled)";
  await waitUI(`!!(${addPayment})`,'payment creation did not load');
  await send('Runtime.evaluate',{expression:`(${addPayment}).click()`});
  await waitUI(`Array.from(document.querySelectorAll('#itemBookingID')).some(select =>
    select.getClientRects().length > 0 && select.options.length > 1 &&
    select.value === '' && select.validity.valueMissing)`,
  'new payment silently selected a booking');
  await send('Runtime.evaluate',{expression:`(() => {
    const select = Array.from(document.querySelectorAll('#itemBookingID')).find(e=>e.getClientRects().length);
    select.selectedIndex = 1;
    select.dispatchEvent(new Event('change', {bubbles:true}));
    document.querySelector('#closeAdminPage').click();
  })()`});
  await waitUI("!!document.querySelector('dialog[open]')",'closing an edited admin page did not require confirmation');
  await send('Runtime.evaluate',{expression:"document.querySelector('dialog[open] #tm-dialog-cancel').click()"});
  await waitUI("location.hash==='#/payments' && !document.querySelector('dialog[open]')",'cancelling close left the payment page');
  await send('Runtime.evaluate',{expression:"document.querySelector('#closeAdminPage').click()"});
  await waitUI("!!document.querySelector('dialog[open]')",'second close did not require confirmation');
  await send('Runtime.evaluate',{expression:"document.querySelector('dialog[open] button[type=submit]').click()"});
  await waitUI("location.hash==='#/' && document.querySelector('#closeAdminPage').hidden",'closing Payments did not return to Home');
  await send('Runtime.evaluate',{expression:"location.hash='/payments?bookingId=107'"});
  await waitUI(`!!(${addPayment}) && document.querySelector('#mainContent').textContent.includes('No payment records found for booking 107.')`,'booking-specific payment creation did not load');
  await send('Runtime.evaluate',{expression:`(${addPayment}).click()`});
  await waitUI("Array.from(document.querySelectorAll('input#itemBookingID')).some(e=>e.getClientRects().length>0&&e.readOnly&&e.value==='107')",'booking-specific payment allowed changing the booking');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('input#itemBookingID')).find(e=>e.getClientRects().length>0).form.querySelector('button[type=button]').click()"});
  await send('Runtime.evaluate',{expression:"location.hash='/refunds?paymentId=1&action=new'"});
  await waitUI("Array.from(document.querySelectorAll('input#itemPaymentID')).some(e=>e.getClientRects().length>0&&e.readOnly&&e.value==='1')",'payment-specific refund allowed changing the payment');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('input#itemPaymentID')).find(e=>e.getClientRects().length>0).form.querySelector('button[type=button]').click()"});
  await waitUI("!Array.from(document.querySelectorAll('a,button')).some(e=>e.textContent.trim()==='User Group')",'standalone User Group still appeared in navigation');
  await send('Runtime.evaluate',{expression:"location.hash='/users'"});
  const deleteButton="Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Delete'&&b.getClientRects().length>0)";
  await waitUI(`!!(${deleteButton})`,'account actions did not render');
  const approvalButton="Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Send approval email'&&b.getClientRects().length>0)";
  await waitUI(`!!(${approvalButton})`,'approval email action did not render for administrators');
  await send('Runtime.evaluate',{expression:`(${approvalButton}).click()`});
  await waitUI("!!document.querySelector('dialog[open]')",'approval email confirmation did not open');
  await send('Runtime.evaluate',{expression:"document.querySelector('dialog[open] button[type=submit]').click()"});
  await waitUI("Array.from(document.querySelectorAll('#mainContent .tm-feedback')).some(e=>e.textContent==='Approval email queued.')",'approval email did not queue from the account row');
  await waitUI(`(() => {
    const header = (${deleteButton}).closest('.tm-admin-record-header');
    const label = header?.querySelector('.tm-disclosure')?.getBoundingClientRect();
    const action = (${deleteButton}).getBoundingClientRect();
    return !!label && label.right < action.left && label.top < action.bottom && action.top < label.bottom;
  })()`,'desktop administration row actions do not align with the account label');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Add user'&&b.getClientRects().length>0).click()"});
  await waitUI(`(() => {
    const age = document.querySelector('#itemAgeGroup');
    const member = document.querySelector('#itemMemberStatus');
    const status = document.querySelector('#itemAccountStatus');
    return age?.value === '0' && age.selectedOptions[0].textContent === 'Not set' &&
      member?.validity.valueMissing && status?.validity.valueMissing &&
      Array.from(status.options).some(option => option.value === '0');
  })()`, 'new account editor defaulted a status or lost the valid zero-valued status');
  await waitUI(`(() => {
    const form = document.querySelector('#itemAgeGroup').form;
    const fields = [...form.children].filter(e=>e.matches('.input-group,.form-group'));
    return getComputedStyle(form).display==='grid' &&
      fields.some((field,i)=>fields.slice(i+1).some(other=>{
        const a=field.getBoundingClientRect(), b=other.getBoundingClientRect();
        return Math.abs(a.top-b.top)<2 && b.left>=a.right+8;
      }));
  })()`,'desktop account form does not have spaced field columns');
  await send('Runtime.evaluate',{expression:"document.querySelector('#itemAgeGroup').form.querySelector('#cancelEditBtn').click()"});
  await send('Runtime.evaluate',{expression:`(${deleteButton}).focus();(${deleteButton}).click()`});
  await waitUI("!!document.querySelector('dialog[open] textarea')",'accessible reason dialog did not open');
  const dialogFocus=await send('Runtime.evaluate',{expression:"document.activeElement.tagName==='TEXTAREA'",returnByValue:true});
  assert.equal(dialogFocus.result.value,true,'dialog did not move focus');
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await waitUI("!document.querySelector('dialog[open]')",'Escape did not cancel the dialog');
  const restoredFocus=await send('Runtime.evaluate',{expression:"document.activeElement.textContent==='Delete'",returnByValue:true});
  assert.equal(restoredFocus.result.value,true,'dialog did not restore focus');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Edit'&&b.getClientRects().length>0).click()"});
  await waitUI("!!document.querySelector('[id^=inlineChangeReason-]')",'account reason is not an inline field');
  await send('Runtime.evaluate',{expression:"Array.from(document.querySelectorAll('#mainContent button')).filter(b=>b.textContent==='Edit'&&b.getClientRects().length>0)[1].click()"});
  await waitUI("document.querySelectorAll('form[id^=inlineEditForm_]').length===2",'second account form did not open');
  await send('Runtime.evaluate',{expression:`window.__accountFetch=window.fetch;window.__accountWrites=0;window.fetch=(url,options)=>{if(String(url).includes('/users/')&&options?.method==='PUT'){window.__accountWrites++;window.__accountURL=String(url);window.__accountBody=JSON.parse(options.body);return Promise.resolve(new Response(JSON.stringify({error:{code:'stale_record',message:'Record changed; reload before saving'}}),{status:409,headers:{'Content-Type':'application/json'}}));}return window.__accountFetch(url,options);};const reason=document.querySelector('[id^=inlineChangeReason-]');reason.value='Browser regression';const form=reason.closest('form');form.querySelector('[id^=itemName-]').value='Preserved account edit';form.requestSubmit();`});
  await waitUI("window.__accountWrites===1 && document.body.textContent.includes('Record changed; reload before saving')",'local conflict feedback missing');
  const preserved=await send('Runtime.evaluate',{expression:"document.querySelector('[id^=inlineChangeReason-]').closest('form').querySelector('[id^=itemName-]').value==='Preserved account edit'&&!document.querySelector('[id^=inlineChangeReason-]').disabled",returnByValue:true});
  assert.equal(preserved.result.value,true,'failed account edit was lost or remained disabled');
  const isolated=await send('Runtime.evaluate',{expression:"window.__accountURL.endsWith('/users/'+document.querySelector('form[id^=inlineEditForm_]').id.split('_').pop())&&window.__accountBody.name==='Preserved account edit'",returnByValue:true});
  assert.equal(isolated.result.value,true,'submitting the first account form targeted another account');
  await waitUI("!!document.querySelector('[data-tm-reload]')",'conflict did not offer explicit reload');
  await send('Runtime.evaluate',{expression:"document.querySelector('[data-tm-reload]').click()"});
  await waitUI("!!document.querySelector('dialog[open]')",'discard confirmation missing');
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
  await waitUI("!document.querySelector('dialog[open]')",'discard cancellation failed');
  const conflictPreserved=await send('Runtime.evaluate',{expression:"document.querySelector('[id^=itemName-]').value==='Preserved account edit'",returnByValue:true});
  assert.equal(conflictPreserved.result.value,true,'cancelled reload discarded edits');
  await send('Runtime.evaluate',{expression:"document.querySelector('[data-tm-reload]').click()"});
  await waitUI("!!document.querySelector('dialog[open]')",'reload confirmation did not reopen');
  await send('Runtime.evaluate',{expression:"document.querySelector('dialog[open] button[type=submit]').click()"});
  await waitUI("document.querySelectorAll('form[id^=inlineEditForm_]').length===0",'confirmed reload did not discard stale forms');
  const users = "Array.from(document.querySelectorAll('#mainContent .tm-disclosure')).filter(b=>b.textContent.includes('Smoke Member')||b.textContent.includes('Other Member'))";
  await waitUI(`${users}.length===2`,'member disclosures did not load');
  await send('Runtime.evaluate',{expression:`${users}[0].querySelector('.tm-disclosure-indicator').click()`});
  await waitUI(`${users}[0].getAttribute('aria-expanded')==='true'`,'user triangle did not expand the row');
  await send('Runtime.evaluate',{expression:`${users}[0].querySelector('.tm-disclosure-indicator').click()`});
  await waitUI(`${users}[0].getAttribute('aria-expanded')==='false'`,'user triangle did not collapse the row');
  await send('Runtime.evaluate',{expression:`${users}.forEach(button=>button.click())`});
  const membershipEdits = "Array.from(document.querySelectorAll('[id=\"userSecurityGroupView.itemListDiv\"] button')).filter(b=>b.textContent==='Edit'&&b.getClientRects().length>0)";
  await waitUI(`${membershipEdits}.length===2`,'membership edit actions did not load');
  const membershipSelects = "Array.from(document.querySelectorAll('select[id^=\"userSecurityGroupView.membership_\"]'))";
  await send('Runtime.evaluate',{expression:`${membershipEdits}.forEach(button=>button.click())`});
  await waitUI(`${membershipSelects}.length===2 && ${membershipSelects}[0].id!==${membershipSelects}[1].id && ${membershipSelects}[1]===document.activeElement`,'membership editors did not use unique controls or focus the last opened select');
  await send('Runtime.evaluate',{expression:`${membershipSelects}[1].form.querySelector('button[id$=_cancel]').click()`});
  await waitUI(`${membershipSelects}.length===1 && document.activeElement===${membershipEdits}[1]`,'cancelling a membership form did not preserve the other form and restore focus');
  await send('Runtime.evaluate',{expression:"window.fetch=window.__accountFetch;location.hash='/securitygroup'"});
  const disclosure="Array.from(document.querySelectorAll('[id=\"securityGroupView.groupCard\"] .tm-disclosure')).find(b=>b.getClientRects().length>0)";
  await waitUI(`!!(${disclosure})`,'semantic disclosure missing');
  await send('Runtime.evaluate',{expression:`(${disclosure}).querySelector('.tm-disclosure-indicator').click()`});
  await waitUI(`(${disclosure}).getAttribute('aria-expanded')==='true'`,'security group triangle did not expand the row');
  await send('Runtime.evaluate',{expression:`(${disclosure}).querySelector('.tm-disclosure-indicator').click()`});
  await waitUI(`(${disclosure}).getAttribute('aria-expanded')==='false'`,'security group triangle did not collapse the row');
  await send('Runtime.evaluate',{expression:`(${disclosure}).focus()`});
  await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Enter',code:'Enter',text:'\r',unmodifiedText:'\r',nativeVirtualKeyCode:13,windowsVirtualKeyCode:13});
  await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Enter',code:'Enter',windowsVirtualKeyCode:13});
  await waitUI("document.activeElement.getAttribute('aria-expanded')==='true'",'keyboard disclosure failed');
  const grantAdd = "Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Add New Resource'&&b.getClientRects().length>0&&!b.disabled)";
  await waitUI(`!!(${grantAdd})`,'expanded group did not offer grant creation');
  await send('Runtime.evaluate',{expression:`(${grantAdd}).click()`});
  const grantForm = "Array.from(document.querySelectorAll('#mainContent form')).find(f=>f.getClientRects().length>0&&f.querySelector('#itemResource'))";
  await waitUI(`(${grantForm})?.querySelectorAll('select').length===3 && !(${grantForm}).querySelector('#itemGroup')`,'grant form did not inherit the expanded group');
  await send('Runtime.evaluate',{expression:`Array.from((${grantForm}).querySelectorAll('button')).find(b=>b.textContent==='Cancel').click()`});
  const flatRecordCases = [
    ["payments","payments","Payment date"],
    ["refunds","refunds","External reference"],
    ["bookingvouchers","bookingVoucher","Pricing"],
    ["securityaccesslevel","accessLevel"],
    ["securityaccessscope","accessScope"],
    ["bookingstatus","bookingStatus"],
    ["securityresource","resource"],
    ["seasons","season"],
    ["tripdifficulty","tripDifficulty"],
    ["tripstatus","tripStatus"],
    ["triptype","tripType"],
    ["useragegroups","userAgeGroup"],
    ["usermemberstatus","userMemberStatus"]
  ];
  await send('Runtime.evaluate',{expression:"location.hash='/questionnaires'"});
  const addQuestionnaire = "Array.from(document.querySelectorAll('#mainContent button')).find(b=>b.textContent==='Add questionnaire'&&!b.hidden&&b.getClientRects().length)";
  await waitUI(`!!(${addQuestionnaire})`,'questionnaire library did not offer creation');
  await send('Runtime.evaluate',{expression:`(${addQuestionnaire}).click()`});
  await waitUI("!!document.querySelector('#questionnaire-name')",'standalone questionnaire editor did not open');
  await send('Runtime.evaluate',{expression:`(() => {
    const name = document.querySelector('#questionnaire-name');
    name.value = 'Browser questionnaire';
    const form = name.form;
    Array.from(form.querySelectorAll('button')).find(b=>b.textContent==='Add question').click();
    form.querySelector('[name=key]').value = 'bring_gear';
    form.querySelector('[name=label]').value = 'What gear will you bring?';
    Array.from(form.querySelectorAll('button')).find(b=>b.textContent==='Preview').click();
    if (!form.textContent.includes('What gear will you bring?')) throw new Error('question preview missing');
    form.requestSubmit();
  })()`});
  await waitUI("Array.from(document.querySelectorAll('.tm-admin-record-summary')).some(row=>row.textContent.includes('Browser questionnaire')&&row.getClientRects().length)",'standalone questionnaire did not publish');
  for (const [route, view, detail] of flatRecordCases) {
    const row = `Array.from(document.getElementById(${JSON.stringify(view+'View.Div')})?.querySelectorAll('.tm-admin-record') || []).find(row=>row.getClientRects().length>0)`;
    await send('Runtime.evaluate',{expression:`location.hash='/${route}'`});
    await waitUI(`!!(${row}) && !(${row}).querySelector('.tm-disclosure, .tm-disclosure-indicator') && ['PUT','DELETE'].every(method=>Array.from((${row}).querySelectorAll('button[data-tm-action]')).some(button=>button.dataset.tmAction===method && button.getClientRects().length>0))`,'flat row or its actions were missing for '+route);
    if (detail) await waitUI(`(${row}).querySelector('.tm-admin-record-summary').textContent.includes(${JSON.stringify(detail)})`,'row details were missing for '+route);
    if (route === 'payments' || route === 'refunds') {
      await send('Runtime.evaluate',{expression:`(${row}).querySelector('button[data-tm-action=PUT]').click()`});
      const edit = `(${row}).querySelector('.inline-record-form form')`;
      await waitUI(`!!(${edit}) && !(${edit}).querySelector('#itemBookingID, #itemPaymentID')`,'finance edit exposed its parent selector for '+route);
      await send('Runtime.evaluate',{expression:`(${edit}).querySelector('#cancelEditBtn').click()`});
    }
  }
  await send('Runtime.evaluate',{expression:"location.hash='/tripcostgroups'"});
  const costDisclosure = "Array.from(document.querySelectorAll('#mainContent .tm-disclosure')).find(b=>b.getClientRects().length>0 && b.getAttribute('aria-controls')?.startsWith('tripCostGroupView.details-'))";
  await waitUI(`(${costDisclosure})?.getAttribute('aria-expanded')==='false'`,'trip cost group disclosure was missing');
  const costPanel = `document.getElementById((${costDisclosure}).getAttribute('aria-controls'))`;
  await send('Runtime.evaluate',{expression:`(${costDisclosure}).querySelector('.tm-disclosure-indicator').click()`});
  await waitUI(`(${costDisclosure}).getAttribute('aria-expanded')==='true' && (${costPanel}).textContent.includes('Cost category')`,'trip cost group did not reveal related prices');
  await send('Runtime.evaluate',{expression:`(${costDisclosure}).click()`});
  await waitUI(`(${costPanel}).hidden`,'trip cost group did not collapse');
  const tripCard = "Array.from(document.querySelectorAll('.tm-admin-record')).find(row=>row.getClientRects().length&&row.textContent.includes('Synthetic trip'))";
  await send('Runtime.evaluate',{expression:"location.hash='/trips'"});
  await waitUI(`!!(${tripCard})?.querySelector('button[data-tm-action=PUT]:not([hidden]):not(:disabled)')`,'admin trip edit action did not render');
  await send('Runtime.evaluate',{expression:`(${tripCard}).querySelector('button[data-tm-action=PUT]').click()`});
  await waitUI(`(() => {
    const row = (${tripCard});
    const host = row?.querySelector(':scope > .tm-admin-inline-edit');
    return !!host?.querySelector('form') && host.contains(document.activeElement) &&
      host.getBoundingClientRect().top >= row.firstElementChild.getBoundingClientRect().bottom;
  })()`,'trip editor or focus was not placed under its record');
  await send('Runtime.evaluate',{expression:`(${tripCard}).querySelector('#cancelEditBtn').click()`});
  await waitUI(`!(${tripCard})?.querySelector('form') && document.activeElement===(${tripCard})?.querySelector('button[data-tm-action=PUT]')`,'trip Cancel did not close the editor and restore row focus');
  const tripDisclosure = `(${tripCard}).querySelector('.tm-admin-record-header > .tm-disclosure')`;
  const tripDetails = `document.getElementById((${tripDisclosure}).getAttribute('aria-controls'))`;
  await waitUI(`(${tripDetails}).hidden`,'trip started expanded');
  await send('Runtime.evaluate',{expression:`(${tripDisclosure}).click()`});
  await waitUI(`(${tripDisclosure}).getAttribute('aria-expanded')==='true' && (${tripDetails}).textContent.includes('Member booking')`,'trip row did not load its bookings');
  await send('Runtime.evaluate',{expression:`(${tripDisclosure}).click()`});
  await waitUI(`(${tripDetails}).hidden`,'trip bookings did not collapse');
  await send('Runtime.evaluate',{expression:"window.__previousGroup=document.querySelector('[id=\"securityGroupView.groupCard\"] .tm-disclosure');location.hash='/securitygroup'"});
  await waitUI(`!!(${disclosure}) && (${disclosure})!==window.__previousGroup`,'security groups did not reopen');
  const groupEdit = `(${disclosure}).closest('.tm-admin-record-header').querySelector('button[data-tm-action=PUT]')`;
  await waitUI(`(${groupEdit})?.disabled===false`,'security group edit action was not enabled');
  await send('Runtime.evaluate',{expression:`(${groupEdit}).click()`});
  await waitUI(`!!(${groupEdit}).closest('.tm-card').querySelector(':scope > .tm-admin-inline-edit > form')`,'security group editor was not placed under its record');
  await send('Runtime.evaluate',{expression:`(${groupEdit}).closest('.tm-card').querySelector('#cancelEditBtn').click()`});
  await waitUI(`document.activeElement===(${groupEdit})`,'security group Cancel did not restore row focus');
  const savedGroup = "Array.from(document.querySelectorAll('[id=\"securityGroupView.groupCard\"]')).find(row=>row.getClientRects().length&&row.querySelector('.tm-disclosure strong')?.textContent==='Updated smoke group')";
  await waitUI(`!!(${savedGroup})`,'synthetic security group row was missing');
  await send('Runtime.evaluate',{expression:`(${savedGroup}).querySelector('button[data-tm-action=PUT]').click()`});
  await waitUI(`!!(${savedGroup}).querySelector(':scope > .tm-admin-inline-edit form')`,'lower security group row did not open its inline form');
  await send('Runtime.evaluate',{expression:`(() => {
    const form = (${savedGroup}).querySelector(':scope > .tm-admin-inline-edit form');
    form.querySelector('#itemName').value = 'Inline save smoke group';
    form.querySelector('#itemDescription').value = 'Verified inline save';
    form.requestSubmit();
  })()`});
  await waitUI("Array.from(document.querySelectorAll('.tm-disclosure strong')).some(e=>e.getClientRects().length&&e.textContent==='Inline save smoke group')",'inline security group save did not refresh the row');
  const savedRecord = JSON.parse((await request(groupPath,'GET',undefined,adminCookie)).body)[0];
  assert.equal(savedRecord.name,'Inline save smoke group','inline save updated the wrong security group');
  assert.equal((await request(groupPath,'DELETE',undefined,adminCookie)).status,200);
  await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
  const mobile=await send('Runtime.evaluate',{expression:"window.innerWidth===390&&!!document.querySelector('meta[name=viewport]')&&document.documentElement.scrollWidth<=window.innerWidth+1",returnByValue:true});
  assert.equal(mobile.result.value,true,'mobile viewport is not configured');
  await waitUI(`(() => {
    const header = (${disclosure}).closest('.tm-admin-record-header').getBoundingClientRect();
    const close = document.querySelector('#closeAdminPage').getBoundingClientRect();
    return header.left>=0 && header.right<=window.innerWidth &&
      close.width<window.innerWidth/2 && document.documentElement.scrollWidth<=window.innerWidth+1;
  })()`,'mobile system administration layout overflows or stretches the close button');

  const appearancePath = `${prefix}/siteAppearance`;
  assert.equal((await request(appearancePath)).status, 401, 'anonymous appearance access');
  const initialAppearance = await request(appearancePath, 'GET', undefined, adminCookie);
  assert.equal(initialAppearance.status, 200, 'SysAdmin appearance access');
  const initialVersion = JSON.parse(initialAppearance.body).version;
  const rejected = {version:initialVersion, action:'publish', theme:{primary:'#ffff00'}};
  assert.equal((await request(appearancePath, 'PUT', rejected, limitedCookie)).status, 403, 'member appearance write');
  assert.equal((await request(appearancePath, 'PUT', rejected, adminCookie)).status, 400, 'low-contrast theme accepted');

  await send('Runtime.evaluate',{expression:"location.hash='/siteappearance'"});
  const appearanceForm = "document.querySelector('form:has(.tm-appearance-fields)')";
  await waitUI(`!!(${appearanceForm})?.getClientRects().length`,'Appearance editor did not open');
  await waitUI("document.documentElement.scrollWidth <= innerWidth + 1",'Appearance editor overflows on mobile');
  await send('Runtime.evaluate',{expression:`(async () => {
    const form = ${appearanceForm};
    form.querySelector('input[type=text]').value='Smoke Club';
    form.querySelector('input[type=color]').value='#166534';
    form.querySelector('select').value='serif';
    const canvas=document.createElement('canvas');
    canvas.width=16; canvas.height=16;
    canvas.getContext('2d').fillRect(0,0,16,16);
    const blob=await new Promise(resolve=>canvas.toBlob(resolve));
    for (const input of form.querySelectorAll('input[type=file]')) {
      const transfer=new DataTransfer();
      transfer.items.add(new File([blob],'smoke.png',{type:'image/png'}));
      input.files=transfer.files;
    }
    form.dispatchEvent(new Event('input',{bubbles:true}));
  })()`,awaitPromise:true});
  await waitUI("document.querySelector('.tm-appearance-preview').textContent.includes('Smoke Club') && getComputedStyle(document.querySelector('.tm-appearance-preview .btn-primary')).backgroundColor==='rgb(22, 101, 52)'",'draft preview did not apply the appearance');
  assert(!(await request('/site-theme.css')).body.includes('#166534'),'draft preview changed the published stylesheet');
  await send('Runtime.evaluate',{expression:`(${appearanceForm}).requestSubmit()`});
  await waitUI("document.querySelector('#appBrand')?.textContent==='Smoke Club' && document.querySelector('#appBrand img')?.naturalWidth===16",'publishing did not reload the app with the new name and logo');
  const themeApplied = "getComputedStyle(document.documentElement).getPropertyValue('--tm-primary').trim()==='#166534'";
  const stale = await request(appearancePath,'PUT',{version:initialVersion,action:'defaults'},adminCookie);
  assert.equal(stale.status,409,'appearance update accepted a stale version');
  assert.equal(JSON.parse(stale.body).error.code,'stale_record');
  assert.equal((await request('/site-icon')).headers['content-type'],'image/png','custom favicon was not served');

  for (const [width,mobile] of [[390,true],[1280,false]]) {
    await send('Emulation.setDeviceMetricsOverride',{width,height:844,deviceScaleFactor:1,mobile});
    for (const path of ['/home.html','/about.html','/contact.html']) {
      await send('Page.navigate',{url:origin+path});
      await waitUI(`${themeApplied} && innerWidth===${width} && document.querySelector('.tm-public-brand')?.textContent==='Smoke Club' && document.querySelector('.tm-public-brand img')?.naturalWidth===16 && document.documentElement.scrollWidth<=innerWidth+1`,'published appearance missing from '+path);
    }
  }
  for (const outcome of ['success','cancel']) {
    await send('Page.navigate',{url:origin+`${prefix}/bookings/checkout/${outcome}/1`});
    await waitUI(`${themeApplied} && document.querySelector('.tm-checkout-result .tm-public-brand')?.textContent==='Smoke Club'`,'checkout '+outcome+' did not inherit published appearance');
  }
  for (const route of ['/', '/about','/contact','/trips','/mybookings','/myprofile','/tripsreport','/payments','/securitygroup','/siteappearance']) {
    await send('Page.navigate',{url:origin+'/#'+route});
    await waitUI(`${themeApplied} && document.querySelector('#appBrand')?.textContent==='Smoke Club' && location.hash===${JSON.stringify('#'+route)}`,'app route did not inherit published appearance '+route);
  }
  await send('Network.deleteCookies',{name:'session',url:origin});
  await send('Page.navigate',{url:origin+'/?smoke=appearance-anonymous#/login-register'});
  await waitUI(`${themeApplied} && document.querySelector('#loginForm.tm-member-form')?.getClientRects().length>0`,'anonymous sign-in did not inherit published appearance');
  await waitUI(`(() => {
    if (document.querySelector('#resetEmail')?.getClientRects().length) return ${themeApplied};
    document.querySelector('#forgotPassword')?.click();
    return false;
  })()`,'password recovery did not inherit published appearance');
  await send('Network.setCookie',{name:'session',value:adminCookie.slice('session='.length),url:origin,secure:true,httpOnly:true,sameSite:'Lax'});
  await send('Page.navigate',{url:origin+'/?smoke=appearance-restore#/siteappearance'});
  await waitUI(`!!(${appearanceForm})?.getClientRects().length`,'Appearance editor did not reopen after publishing');
  await send('Runtime.evaluate',{expression:`Array.from((${appearanceForm}).querySelectorAll('button')).find(b=>b.textContent==='Restore previous').click()`});
  await waitUI("!!document.querySelector('dialog[open]')",'restore previous did not ask for confirmation');
  await send('Runtime.evaluate',{expression:"document.querySelector('#tm-dialog-confirm').click()"});
  await waitUI("document.querySelector('#appBrand')?.textContent==='Trip Manager' && !document.querySelector('#appBrand img')",'restore did not restore the original name and logo');
  assert.equal((await request('/site-icon')).headers['content-type'],'image/x-icon','restoring did not restore the favicon');
  await send('Network.deleteCookies',{name:'session',url:origin});
  await send('Page.navigate',{url:origin+'/?smoke=appearance-restored#/login-register'});
  await waitUI("document.querySelector('#loginForm.tm-member-form')?.getClientRects().length>0",'sign-in did not render after restoring appearance');
  assert.equal(exceptions.length,0,`browser exceptions: ${exceptions.join(', ')}`);
  console.log('Real-browser WASM, account forms, appearance publication and restore, keyboard and mobile checks passed');
} finally {
  socket?.close();
  try {
    browser.kill('SIGTERM');
  } catch (error) {
    if (!(error instanceof TypeError)) throw error;
  }
  await browser.status;
}
