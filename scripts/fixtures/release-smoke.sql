-- Synthetic fixtures for a disposable release-verification database only.
CREATE ROLE tm_smoke_api LOGIN PASSWORD 'synthetic-api';
INSERT INTO st_users(id,name,username,email,member_status_id,user_age_group_id,user_account_status_id,user_birth_date)
VALUES(1,'Smoke Member <img src=x onerror="window.__tmXss=true">','smoke-member','member@example.test',1,1,2,'1990-01-01'),
      (2,'Other Member','other-member','other@example.test',1,1,2,'1990-01-01');
SELECT setval(pg_get_serial_sequence('st_users','id'),2,true);
INSERT INTO st_user_group(user_id,group_id) VALUES(1,1),(2,1);
WITH limited_group AS (
  INSERT INTO st_group(name) VALUES('Smoke booking member') RETURNING id
)
INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT limited_group.id,gr.resource_id,gr.access_level_id,gr.access_scope_id
FROM limited_group CROSS JOIN st_group_resource gr JOIN et_resource r ON r.id=gr.resource_id
WHERE gr.group_id=1 AND r.name IN ('auth','myBookings','bookings','bookingPeople');
UPDATE st_user_group SET group_id=(SELECT id FROM st_group WHERE name='Smoke booking member') WHERE user_id=2;
INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT 1,r.id,a.id,s.id FROM et_resource r CROSS JOIN et_access_level a CROSS JOIN et_access_scope s
WHERE r.name='trips' AND a.name='PUT' AND s.name='own';
INSERT INTO st_group_resource(group_id,resource_id,access_level_id,access_scope_id)
SELECT 1,r.id,a.id,s.id FROM et_resource r CROSS JOIN et_access_level a CROSS JOIN et_access_scope s
WHERE r.name='tripType' AND a.name='GET' AND s.name='any' ON CONFLICT DO NOTHING;
INSERT INTO at_trip_cost_groups(id,description) VALUES(1,'Synthetic prices');
INSERT INTO at_trip_costs(trip_cost_group_id,member_status_id,user_age_group_id,season_id,amount) VALUES(1,1,1,1,10);
WITH questionnaire AS (
  INSERT INTO at_questionnaires(name) VALUES('Synthetic booking questions') RETURNING id
)
INSERT INTO at_questionnaire_revisions(questionnaire_id,revision,questions)
SELECT questionnaire.id,1,'[
  {"key":"need_transport","label":"Do you need transport?","type":"yes_no","required":true},
  {"key":"offer_transport","label":"Can you offer transport?","type":"yes_no","required":true},
  {"key":"equipment","label":"What equipment do you need?","type":"text","required":false}
]'::jsonb FROM questionnaire;
INSERT INTO at_trips(id,owner_id,trip_name,from_date,to_date,trip_status_id,trip_type_id,trip_cost_group_id,max_participants)
VALUES(1,1,'Synthetic trip','2026-01-01','2026-01-03',2,1,1,10);
INSERT INTO at_bookings(id,owner_id,trip_id,notes,from_date,to_date,booking_status_id,requires_participant_details)
VALUES(1,1,1,'Member booking','2026-01-01','2026-01-02',1,false),(2,2,1,'Other booking','2026-01-01','2026-01-02',1,false);
INSERT INTO at_booking_people(owner_id,booking_id,person_id) VALUES(1,1,1),(2,2,2);
INSERT INTO at_booking_vouchers(code,fixed_cost,expiry_date) VALUES('SMOKE-FREE',0,CURRENT_DATE+30);
UPDATE at_bookings SET voucher_code='SMOKE-FREE' WHERE id=1;
INSERT INTO at_bookings(id,owner_id,trip_id,notes,from_date,to_date,booking_status_id)
SELECT n,1,1,'Synthetic page item','2026-01-01','2026-01-02',1 FROM generate_series(3,107)n;
SELECT setval(pg_get_serial_sequence('at_bookings','id'),107,true);
INSERT INTO at_payments(booking_id,payment_date,amount,payment_method) VALUES(106,CURRENT_DATE,10,'Cash');
INSERT INTO at_refunds(payment_id,refund_date,amount,reason,external_ref)
SELECT id,CURRENT_DATE,1,'Synthetic refund','SMOKE REF' FROM at_payments WHERE booking_id=106;
INSERT INTO st_token(user_id,name,host,token,token_valid,valid_from,valid_to)
VALUES(1,'login-otp','tm-smoke','sha256:'||encode(sha256(convert_to('synthetic-release-otp','UTF8')),'hex'),true,NOW()-INTERVAL '1 minute',NOW()+INTERVAL '15 minutes'),
      (1,'login-otp','tm-smoke','sha256:'||encode(sha256(convert_to('synthetic-pricing-member-otp','UTF8')),'hex'),true,NOW()-INTERVAL '1 minute',NOW()+INTERVAL '15 minutes'),
      (2,'login-otp','tm-smoke','sha256:'||encode(sha256(convert_to('synthetic-booking-otp','UTF8')),'hex'),true,NOW()-INTERVAL '1 minute',NOW()+INTERVAL '15 minutes'),
      (1,'password-login-otp','tm-smoke','sha256:'||encode(sha256(convert_to('synthetic-password-otp','UTF8')),'hex'),true,NOW()-INTERVAL '1 minute',NOW()+INTERVAL '15 minutes');
INSERT INTO st_users(id,name,username,email,member_status_id,user_age_group_id,user_account_status_id,user_birth_date)
VALUES(3,'Smoke Administrator','smoke-admin','admin@example.test',1,1,2,'1990-01-01');
INSERT INTO st_user_group(user_id,group_id) VALUES(3,3);
SELECT setval(pg_get_serial_sequence('st_users','id'),3,true);
INSERT INTO st_token(user_id,name,host,token,token_valid,valid_from,valid_to)
VALUES(3,'login-otp','tm-smoke','sha256:'||encode(sha256(convert_to('synthetic-admin-otp','UTF8')),'hex'),true,NOW()-INTERVAL '1 minute',NOW()+INTERVAL '15 minutes');
INSERT INTO booking_v2.at_trips(title,start_date,end_date,leader_id,requirements)
VALUES('Synthetic free hike',(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date+1,(CURRENT_TIMESTAMP AT TIME ZONE 'Pacific/Auckland')::date+2,2,'Bring hiking boots');
WITH stock AS (
  INSERT INTO booking_v2.at_inventory(kind,name,units) VALUES ('equipment','Synthetic tent',2) RETURNING id
), variant AS (
  INSERT INTO booking_v2.at_inventory_variants(inventory_id,name,charging_unit)
  SELECT id,'Synthetic day rate','day' FROM stock RETURNING id
)
INSERT INTO booking_v2.at_inventory_variant_prices(variant_id,effective_on,amount_minor)
SELECT id,CURRENT_DATE-1,0 FROM variant;
WITH plan AS (
  INSERT INTO booking_v2.at_membership_plans(name,kind) VALUES ('Synthetic life membership','life') RETURNING id
)
INSERT INTO booking_v2.at_membership_prices(plan_id,effective_on,amount_minor)
SELECT id,CURRENT_DATE-1,0 FROM plan;
WITH approval_trip AS (
  INSERT INTO booking_v2.at_trips(title,start_date,end_date,leader_id,requirements,paid_entry,leader_approval)
  VALUES('Synthetic approval hike',CURRENT_DATE+2,CURRENT_DATE+3,3,'',true,true) RETURNING id
)
INSERT INTO booking_v2.at_trip_entry_variants(trip_id,name,amount_minor)
SELECT id,'Free attendance',0 FROM approval_trip;
