package migrations

import (
	"testing"

	"github.com/lib/pq"
)

func TestSharedFeesOnPopulatedUpgrade(t *testing.T) {
	const first = "0085_shared_fee_schedules.sql"
	db := schemaBefore(t, first)
	_, err := db.Exec(`
        INSERT INTO at_trip_cost_groups(description) VALUES ('Original weekend');
        INSERT INTO at_trip_costs(trip_cost_group_id,member_status_id,user_age_group_id,season_id,amount)
            VALUES(1,1,1,1,19.95);
        INSERT INTO st_users(id,name,username,email,member_status_id,membership_validity)
            VALUES(7,'Synthetic member','test-fees','fees@example.test',1,'[2026-01-01,2026-03-01)');
        UPDATE et_member_status SET status=CASE id WHEN 1 THEN 'Yes' ELSE 'No' END;
        INSERT INTO at_trips(owner_id,trip_name,trip_status_id,trip_type_id,trip_cost_group_id)
            VALUES(7,'Synthetic trip',1,1,1);
        INSERT INTO at_tm2_membership_terms(user_id,valid_dates) VALUES(7,'[2026-06-01,2026-09-01)');
        INSERT INTO at_tm2_products(name,state,visibility) VALUES ('Hire','published','authenticated'),('Dues','published','authenticated');
        INSERT INTO at_tm2_stock_pools(product_id,name,stock_unit,quantity) VALUES(1,'Tents','item_day',2);
        INSERT INTO at_tm2_variants(product_id,stock_pool_id,name,price_minor,currency,charge_unit,stock_code)
            VALUES(1,1,'Standard',1251,'NZD','day','TENT'),(2,NULL,'Annual',5001,'NZD','membership_term','MEM');
        INSERT INTO at_tm2_variant_rates(product_id,variant_id,age_group_id,is_member) VALUES(1,1,1,true);
    `)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range Names() {
		if name < first || name > "0087_application_object_names.sql" {
			continue
		}
		ddl, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(ddl)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var ok bool
	if err := db.Get(&ok, `SELECT (SELECT count(*) FROM at_fee_rates)=3
       AND (SELECT count(*) FROM at_trip_costs)=1 AND (SELECT count(*) FROM at_trip_cost_groups)=1
       AND (SELECT amount_minor FROM at_fee_rates WHERE id=1)=1995
       AND (SELECT price_minor FROM at_tm2_variants WHERE stock_code='TENT')=1251
       AND (SELECT price_minor FROM at_tm2_variants WHERE stock_code='MEM')=5001
       AND (SELECT count(*) FROM at_tm2_variant_eligibility)=1
       AND is_member_on(7,'2026-02-28') AND NOT is_member_on(7,'2026-03-01')
       AND is_member_on(7,'2026-06-01') AND NOT is_member_on(7,'2026-09-01')`); err != nil || !ok {
		t.Fatalf("prices, eligibility or term boundaries changed: %v", err)
	}
	if _, err := db.Exec(`UPDATE at_trip_costs SET amount=24.30 WHERE id=1;
      UPDATE at_fee_rates SET amount=13.20 WHERE rate_key='TENT';
      UPDATE et_member_status SET status='Paid member' WHERE id=1;
      UPDATE at_tm2_membership_terms SET revoked_at=now() WHERE user_id=7`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&ok, `SELECT (SELECT amount_minor FROM at_fee_rates WHERE id=1)=2430
        AND (SELECT price_minor FROM at_tm2_variants WHERE id=1)=1320
        AND is_member_on(7,'2026-01-01') AND NOT is_member_on(7,'2026-06-01')`); err != nil || !ok {
		t.Fatalf("fee writes, renamed member status or term revocation failed: %v", err)
	}
	for _, query := range []string{
		"UPDATE at_trips SET trip_cost_group_id=(SELECT id FROM at_cost_groups WHERE fee_type='hire')",
		"UPDATE at_fee_rates SET season_id=1 WHERE fee_type='membership'",
		"UPDATE at_fee_rates SET charge_unit='day' WHERE fee_type='membership'",
		"UPDATE at_tm2_stock_pools SET stock_unit='bed_night' WHERE id=1",
		"INSERT INTO at_trip_costs(trip_cost_group_id,member_status_id,user_age_group_id,season_id,amount) VALUES(1,1,1,1,1)",
		"UPDATE at_tm2_product_variants SET fee_rate_id=(SELECT id FROM at_fee_rates WHERE fee_type='membership') WHERE id=1",
	} {
		if _, err := db.Exec(query); err == nil {
			t.Fatalf("invalid change accepted: %s", query)
		} else if pg, ok := err.(*pq.Error); !ok || pg.Code.Class() != "23" {
			t.Fatalf("expected integrity failure: %v", err)
		}
	}
}
