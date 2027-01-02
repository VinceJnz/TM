import assert from 'node:assert/strict'
import test from 'node:test'
import { departures, bookingDefault, previewDates, series, exportCSV, importCSV, wallTime, stateLabel } from '../src/tripPlanning.ts'

const first = {location:'Mountain',trip_type_id:1,name:'Ski, club', description:'=1+1\n"Welcome"', time_zone:'Pacific/Auckland',
  starts_at:'2027-06-05T09:00:00+12:00',ends_at:'2027-06-06T17:00:00+12:00',
  booking_opens_at:'2027-05-04T14:00:00+12:00',booking_closes_at:'2027-06-04T12:00:00+12:00',
  cancellation_cutoff_at:'2027-06-03T09:00:00+12:00',cancellation_penalty_bps:1500,
  response_retention_months:6,committee_group_id:5,planning_group_id:4,leader_user_id:null,capacity:13}

test('17 separate winter weekends with local times across the September clock change',()=>{
  const trips = series(first,1,'2027-09-25')
  assert.equal(trips.length,17)
  assert.equal(trips[16].draft?.starts_at,'2027-09-25T09:00:00+12:00')
  assert.equal(trips[16].draft?.ends_at,'2027-09-26T17:00:00+13:00')
  assert.equal(trips[16].draft?.cancellation_cutoff_at,'2027-09-23T09:00:00+12:00')
  assert.notEqual(trips[1].draft,trips[0].draft)
  assert.throws(()=>series(first,0,'2027-09-25'))
  assert.throws(()=>series(first,1,'2030-09-25'))
  assert.equal(wallTime('2027-09-26T04:00:00Z',first.time_zone),'2027-09-26T17:00')
})
test('count includes the first trip and preserves publication openings across local time changes',()=>{
  assert.deepEqual(departures('2027-06-05',2,3),['2027-06-05','2027-06-19','2027-07-03'])
  assert.equal(departures('2027-06-05',1,100).length,100)
  for (const count of [0,1.3,101]) assert.throws(()=>departures('2027-06-05',1,count))
  assert.equal(bookingDefault('2027-09-27T09:00',5),'2027-09-22T09:00')
  const draft = {...first,booking_opens_at:null}
  const trips = series(draft,1,17)
  assert.equal(trips[16].draft?.booking_opens_at,null)
  assert.equal(importCSV(exportCSV([draft]))[0].draft?.booking_opens_at,null)
})
test('monthly trips keep the original day and show short months as skipped',()=>{
  const rows = series({...first,starts_at:'2027-01-31T09:00:00+13:00',ends_at:'2027-02-01T17:00:00+13:00',
    booking_opens_at:'2027-01-01T09:00:00+13:00',booking_closes_at:'2027-01-30T17:00:00+13:00',
    cancellation_cutoff_at:'2027-01-27T17:00:00+13:00'},1,'2027-03-31',true)
  assert.equal(rows.length,3)
  assert.match(rows[1].error ?? '',/no such day/)
  assert.equal(rows[2].draft?.ends_at,'2027-04-01T17:00:00+13:00')
  assert.match(previewDates({...first,starts_at:'2027-01-01T22:00',ends_at:'2027-01-01T23:00'}),/^1 Jan 2027$/)
})
test('CSV preserves quoted, multiline and formula-like values while excluding private fields',()=>{
  const full = {...first,answers:'private',payment_id:123,id:78}
  const csv = exportCSV([full,{...first,name:"'Literal"}])
  assert.ok(!csv.includes('private') && !csv.includes('payment_id'))
  assert.ok(csv.includes("'=1+1"))
  const rows = importCSV(csv)
  assert.deepEqual(rows[0].draft,first)
  assert.equal(rows[1].draft?.name,"'Literal")
  assert.throws(()=>importCSV('abc'))
  assert.throws(()=>importCSV(csv+'"unterminated'))
  assert.equal(importCSV(csv+'1,invalid')[2].error?.includes('format'),true)
  assert.throws(()=>importCSV(exportCSV(Array(101).fill(first))))
})
test('cancelled and advertised trips remain distinct from completed departures',()=>{
  const ended={ends_at:'2000-01-01T08:00:00Z'}
  assert.equal(stateLabel({...ended,state:'published'}),'completed')
  assert.equal(stateLabel({...ended,state:'cancelled'}),'cancelled')
  assert.equal(stateLabel({...ended,state:'draft',advertised:true}),'advertised')
})
