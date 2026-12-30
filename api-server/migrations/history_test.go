package migrations

import (
	"context"
	"testing"

	"api-server/v2/modelMethods/bookings"
	"api-server/v2/modelMethods/resourcequery"
	"api-server/v2/modelMethods/tripreport"
	"api-server/v2/modelMethods/trips"
)

func TestHistoricalConversion(t *testing.T) {
	const migration = "0088_historical_records.sql"
	db := schemaBefore(t, migration)
	_, err := db.Exec(`
    INSERT INTO st_users(id,name,username,email) VALUES
        (1,'First','first-history','first@example.test'),(2,'Other','other-history','other@example.test');
    INSERT INTO at_questionnaires(id,name) VALUES(901,'Old form');
    INSERT INTO at_questionnaire_revisions(id,questionnaire_id,revision,questions) VALUES(901,901,1,'[]');
    INSERT INTO at_trips(id,owner_id,trip_name,trip_type_id,trip_status_id,from_date,to_date,questionnaire_revision_id,max_participants)
        VALUES(1,1,'Original weekend',1,1,'2025-05-02','2025-05-04',901,12);
    INSERT INTO at_bookings(id,owner_id,trip_id,from_date,to_date,booking_status_id,booking_price,currency)
        VALUES(1,1,1,'2025-05-02','2025-05-04',3,32.15,'NZD'),
              (2,2,1,'2025-05-02','2025-05-05',1,NULL,NULL);
    INSERT INTO at_booking_people(id,owner_id,booking_id,person_id,questionnaire_revision_id,trip_answers,trip_answer_history)
        VALUES(1,1,1,1,901,'{"synthetic":"answer"}','{"archive":[]}'::jsonb);
    INSERT INTO at_payments(id,booking_id,payment_date,amount,payment_method)
        VALUES(1,1,'2025-04-20',32.15,'manual');
    INSERT INTO at_refunds(id,payment_id,refund_date,amount,reason)
        VALUES(1,1,'2025-04-21',0.05,'test');
    INSERT INTO at_tm2_bookings(owner_user_id,start_date,end_date) VALUES(2,'2026-01-01','2026-01-02');
    `)
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := files.ReadFile(migration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := db.Get(&ok, `SELECT
        (SELECT count(*)=6 FROM at_tm2_history_import WHERE kind<>'revision')
        AND EXISTS(SELECT FROM at_tm2_history_import WHERE record_key='legacy:revision:901')
        AND EXISTS(SELECT FROM at_tm2_history_import WHERE record_key='legacy:refund:1' AND parent_key='legacy:payment:1' AND amount_minor=5)
        AND EXISTS(SELECT FROM at_tm2_history_import WHERE record_key='legacy:payment:1' AND parent_key='legacy:booking:1' AND amount_minor=3215)
        AND EXISTS(SELECT FROM at_tm2_history_import WHERE record_key='legacy:booking:2' AND amount_minor IS NULL
            AND review_reasons @> ARRAY['no_recorded_price','no_currency','outside_trip'])
        AND EXISTS(SELECT FROM at_tm2_history_import WHERE record_key='legacy:participant:1' AND source_revision_id=901)
        AND EXISTS(SELECT FROM at_booking_people WHERE id=1 AND trip_answers='{"synthetic":"answer"}' AND trip_answer_history='{"archive":[]}')
        AND (SELECT count(*)=1 FROM at_tm2_bookings WHERE owner_user_id=2 AND state='draft')
        AND NOT EXISTS(SELECT FROM at_tm2_events)
        AND NOT EXISTS(SELECT FROM at_tm2_payments)
        AND NOT EXISTS(SELECT FROM at_tm2_booking_lines)
        AND NOT EXISTS(SELECT FROM at_tm2_participant_answers)`); err != nil || !ok {
		t.Fatalf("unsafe history mapping: %v", err)
	}

	ctx := context.Background()
	page := resourcequery.Page{Limit: 25, Cursor: true}
	events, _, err := (trips.Store{DB: db}).List(ctx, page)
	if err != nil || len(events) != 1 || events[0].Name != "Original weekend" {
		t.Fatalf("trip read: %v", err)
	}
	store := bookings.Store{DB: db}
	for _, actor := range []int{1, 2} {
		rows, _, err := store.ListMy(ctx, actor, page, tripreport.ScheduleFilter{Past: true})
		if err != nil || len(rows) != 1 || rows[0].ID != actor || rows[0].TripFromDate.Day() != 2 ||
			rows[0].TripToDate.Day() != 4 || rows[0].HasPaymentHistory != (actor == 1) {
			t.Fatalf("wrong booking scope for %d: %v", actor, err)
		}
	}
	page.After = 1
	rows, _, err := store.ListMy(ctx, 1, page, tripreport.ScheduleFilter{})
	if err != nil || len(rows) != 0 {
		t.Fatalf("cursor disclosed another account: %v", err)
	}
}
