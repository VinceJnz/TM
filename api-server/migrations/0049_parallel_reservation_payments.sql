DO $migration$
DECLARE
    namespace text := CASE WHEN current_schema()='public' THEN 'booking_v2'
        ELSE 'booking_v2_' || md5(current_schema()) END;
BEGIN
    EXECUTE format($ddl$
        CREATE TABLE %1$I.at_reservation_checkout (
            id text PRIMARY KEY CHECK (left(id,3)='v2-'),
            reservation_id integer NOT NULL UNIQUE REFERENCES %1$I.at_inventory_reservations(id),
            amount_minor bigint NOT NULL CHECK (amount_minor>0),
            email text NOT NULL,
            return_url text NOT NULL,
            expires_at timestamptz NOT NULL,
            reconcile_after timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
            session_id text UNIQUE,
            checkout_url text,
            state text NOT NULL DEFAULT 'open' CHECK (state IN ('open','paid','expired'))
        );
        CREATE INDEX ON %1$I.at_reservation_checkout (reconcile_after,expires_at) WHERE state='open';
        CREATE TABLE %1$I.at_reservation_payments (
            checkout_id text PRIMARY KEY REFERENCES %1$I.at_reservation_checkout(id),
            session_id text NOT NULL UNIQUE,
            event_id text NOT NULL UNIQUE,
            amount_minor bigint NOT NULL CHECK (amount_minor>0),
            currency text NOT NULL CHECK (currency='nzd'),
            paid_at timestamptz NOT NULL
        );
    $ddl$,namespace);
END;
$migration$;
