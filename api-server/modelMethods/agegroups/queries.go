// Package agegroups keeps the account and original trip queries on the same
// non-overlapping, whole-year ranges as the TM2 pricing functions.
package agegroups

const clubDay = `(statement_timestamp() AT TIME ZONE 'Pacific/Auckland')::date`

// CurrentID is used with st_users, including INSERT/UPDATE RETURNING. The
// compatibility API uses zero when there is no DOB or no configured band.
const CurrentID = `COALESCE((SELECT band.id FROM et_user_age_groups band
	WHERE st_users.user_birth_date BETWEEN DATE '1900-01-01' AND ` + clubDay + `
	AND band.age @> extract(year FROM age(` + clubDay + `, st_users.user_birth_date))::integer), 0)`

// TripID expects original booking atb, participant stu and trip t. Preserve the
// original rate lookup alongside a recorded price. For unpriced bookings with
// a DOB, a gap in the configured ranges must never select a stale rate.
const TripID = `CASE
	WHEN atb.booking_price IS NOT NULL AND stu.user_age_group_id IS NOT NULL THEN stu.user_age_group_id
	WHEN stu.user_birth_date IS NULL OR stu.user_birth_date < DATE '1900-01-01' THEN stu.user_age_group_id
	ELSE (SELECT band.id FROM et_user_age_groups band
		WHERE stu.user_birth_date <= t.from_date::date
		AND band.age @> extract(year FROM age(t.from_date::date, stu.user_birth_date))::integer)
	END`
