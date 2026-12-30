package trips

const (
	qryGetAll = `SELECT e.version,e.source_id AS id,e.owner_user_id AS owner_id,e.name AS trip_name,
        e.location,e.start_date AS from_date,e.end_date AS to_date,e.max_participants,
        e.created,e.modified,e.trip_status_id,e.trip_type_id,e.difficulty_level_id,
        e.cost_group_id AS trip_cost_group_id,e.description,d.level AS difficulty_level,
        e.source_status AS trip_status,roster.participants
    FROM vt_tm2_history_events e
    LEFT JOIN et_trip_difficulty d ON d.id=e.difficulty_level_id
    LEFT JOIN (
        SELECT b.trip_id,count(p.id) AS participants FROM at_bookings b
        JOIN at_booking_people p ON p.booking_id=b.id GROUP BY b.trip_id
    ) roster ON roster.trip_id=e.source_id`
	qryGet = `SELECT att.version,att.id,att.owner_id,att.trip_name,att.location,att.from_date,att.to_date,att.max_participants,att.created,att.modified,att.trip_status_id,att.trip_type_id,att.difficulty_level_id,att.trip_cost_group_id,att.description, etts.status as trip_status
					FROM at_trips att
					LEFT JOIN et_trip_status etts ON etts.id=att.trip_status_id
					WHERE att.id = $1`
	qryCreate = `INSERT INTO at_trips (owner_id, trip_name, location, difficulty_level_id, from_date, to_date, max_participants, trip_status_id, trip_type_id, trip_cost_group_id, description) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`
	qryUpdate = `UPDATE at_trips SET (trip_name, location, difficulty_level_id, from_date, to_date, max_participants, trip_status_id, trip_type_id, trip_cost_group_id) = ($4, $5, $6, $7, $8, $9, $10, $11, $12), description = COALESCE($13, description) WHERE id = $1 AND (owner_id = $2 OR LOWER($3)='any') RETURNING description`
	qryDelete = `DELETE FROM at_trips WHERE id = $1 AND (owner_id = $2 OR LOWER($3)='any')`
)
