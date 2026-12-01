package migrations

import (
	"api-server/v2/internal/testdb"
	"context"
	"testing"
)

func TestQuestionnaireLibraryPreservesLegacyAnswers(t *testing.T) {
	db := testdb.Open(t, `CREATE TABLE schema_migrations (
		version text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now()
	)`)
	ctx := context.Background()
	for _, name := range Names() {
		if name == "0041_retire_group_bookings.sql" {
			break
		}
		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		ALTER TRIGGER set_modified ON at_trips RENAME TO set_modified_timestamp_at_trips;
		ALTER TRIGGER set_modified ON at_bookings RENAME TO set_modified_timestamp_at_bookings;
		ALTER TRIGGER set_modified ON at_booking_people RENAME TO set_modified_timestamp_at_booking_people;
		ALTER TABLE at_booking_people ENABLE ALWAYS TRIGGER set_modified_timestamp_at_booking_people;
		INSERT INTO st_users(id,name,username,email) VALUES (1,'Synthetic','synthetic','synthetic@example.test');
		INSERT INTO at_trips(id,owner_id,trip_name,trip_status_id,trip_type_id) VALUES
			(1,1,'Published trip',2,1),(2,1,'Default trip',2,1);
		INSERT INTO at_group_bookings(id,group_name,owner_id) VALUES (1,'Retired group',1);
		INSERT INTO at_bookings(id,owner_id,trip_id,booking_status_id,group_booking_id) VALUES (1,1,1,1,1);
		INSERT INTO at_trip_questionnaires(trip_id,revision,questions) VALUES
			(1,1,'[{"key":"original","label":"Original wording","type":"yes_no","required":true}]'),
			(1,2,'[{"key":"replacement","label":"New wording","type":"text","required":true}]');
		INSERT INTO at_booking_people(id,owner_id,booking_id,person_id,questionnaire_revision,trip_answers,trip_answer_history,modified)
			VALUES (1,1,1,1,1,'{"original":false}','{"1:2":{"replacement":"historical"}}','2024-01-01');
		INSERT INTO at_checkout_attempts(id,booking_id,amount_minor,email,title,description,domain,expires_at)
			VALUES ('synthetic',1,500,'synthetic@example.test','Booking','Synthetic booking','example.test',now()+interval '1 day');
	`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"0041_retire_group_bookings.sql", "0042_questionnaire_library.sql"} {
		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var preserved bool
	if err := db.Get(&preserved, `
		SELECT b.questionnaire_revision_id=p.questionnaire_revision_id
		   AND t.questionnaire_revision_id<>p.questionnaire_revision_id
		   AND original.questions->0->>'label'='Original wording'
		   AND p.trip_answers='{"original":false}'::jsonb
		   AND p.modified='2024-01-01'
		   AND p.trip_answer_history->'1:2'->>'replacement'='historical'
		   AND EXISTS (SELECT FROM at_questionnaire_legacy_revisions legacy
		      JOIN at_questionnaire_revisions historical ON historical.id=legacy.published_revision_id
		      WHERE legacy.trip_id=1 AND legacy.revision=2 AND historical.questions->0->>'label'='New wording')
		   AND EXISTS (SELECT FROM at_trips WHERE id=2 AND questionnaire_revision_id IS NOT NULL)
		   AND to_regclass('at_group_bookings') IS NULL
		FROM at_booking_people p
		JOIN at_bookings b ON b.id=p.booking_id
		JOIN at_trips t ON t.id=b.trip_id
		JOIN at_questionnaire_revisions original ON original.id=p.questionnaire_revision_id
		WHERE p.id=1
	`); err != nil || !preserved {
		t.Fatalf("legacy booking, questionnaire or archive changed: preserved=%t: %v", preserved, err)
	}
	if _, err := db.Exec("UPDATE at_booking_people SET notes='blocked' WHERE id=1"); err == nil {
		t.Fatal("migration removed the checkout write lock")
	}
	var triggerMode string
	if err := db.Get(&triggerMode, `SELECT tgenabled FROM pg_trigger
		WHERE tgrelid='at_booking_people'::regclass AND tgname='set_modified_timestamp_at_booking_people'`); err != nil || triggerMode != "A" {
		t.Fatalf("migration changed the timestamp trigger mode: %s, %v", triggerMode, err)
	}
}
