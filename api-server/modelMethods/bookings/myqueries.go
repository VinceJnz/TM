package bookings

import "api-server/v2/modelMethods/tripreport"

const myListQuery = `SELECT h.source_id AS id,h.owner_user_id AS owner_id,h.source_trip_id AS trip_id,
    COALESCE(b.notes,'') AS notes,h.starts_at AS from_date,h.ends_at AS to_date,
    h.source_status_id AS booking_status_id,b.created,b.modified,b.booking_date,
    h.recorded_amount AS booking_price,b.payment_date,b.amount_paid,b.currency,b.stripe_session_id,
    b.voucher_code,h.has_payment_history,h.source_status AS status,
    totals.participants,totals.booking_cost,h.title AS trip_name,owner.name AS owner_name,
    t.from_date AS trip_from_date,t.to_date AS trip_to_date
    FROM vt_tm2_history_bookings h
    JOIN at_bookings b ON b.id=h.source_id
    JOIN at_trips t ON t.id=h.source_trip_id
    LEFT JOIN st_users owner ON owner.id=h.owner_user_id
    LEFT JOIN LATERAL (
        SELECT count(person.name) AS participants,
            sum(rate.amount)*(extract(epoch FROM (h.ends_at-h.starts_at))/86400) AS booking_cost
        FROM at_booking_people p
        LEFT JOIN st_users person ON person.id=p.person_id
        LEFT JOIN at_trip_costs rate ON rate.trip_cost_group_id=t.trip_cost_group_id
            AND rate.member_status_id=person.member_status_id AND rate.user_age_group_id=person.user_age_group_id
        WHERE p.booking_id=h.source_id
    ) totals ON true
    WHERE h.owner_user_id=$7 AND ` + tripreport.SchedulePredicates + `
    ORDER BY h.title,h.source_id`
