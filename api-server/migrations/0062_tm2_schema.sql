-- Give each isolated application schema its own TM2 namespace.
DO $migration$
DECLARE
    tm2_namespace text := CASE current_schema()
        WHEN 'public' THEN 'tm2'
        ELSE 'tm2_' || md5(current_schema())
    END;
BEGIN
    EXECUTE replace($ddl$
-- TM2 owns its records. Foreign keys outside tm2 reference shared identity and lookups.
-- No seed data or runtime grants are installed by this migration.
CREATE SCHEMA __tm2_schema__;

CREATE TABLE __tm2_schema__.age_ranges (
    age_group_id integer PRIMARY KEY REFERENCES et_user_age_groups(id),
    ages int4range NOT NULL CHECK (NOT isempty(ages) AND lower(ages) >= 0 AND NOT lower_inf(ages)),
    EXCLUDE USING gist (ages WITH &&)
);

-- Dated evidence of eligibility. Populate from an authoritative membership workflow.
CREATE TABLE __tm2_schema__.membership_terms (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id integer NOT NULL REFERENCES st_users(id),
    valid_dates daterange NOT NULL CHECK (NOT isempty(valid_dates) AND NOT lower_inf(valid_dates) AND NOT upper_inf(valid_dates)),
    revoked_at timestamptz
);
CREATE INDEX ON __tm2_schema__.membership_terms (user_id) WHERE revoked_at IS NULL;

CREATE TABLE __tm2_schema__.products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    visibility text NOT NULL DEFAULT 'restricted' CHECK (visibility IN ('authenticated', 'restricted')),
    data jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(data) = 'object'),
    state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'published', 'retired')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0)
);

CREATE TABLE __tm2_schema__.product_groups (
    product_id bigint NOT NULL REFERENCES __tm2_schema__.products(id),
    group_id integer NOT NULL REFERENCES st_group(id),
    PRIMARY KEY (product_id, group_id)
);

-- Pricing variants can share one physical pool (such as 30 beds per night).
CREATE TABLE __tm2_schema__.stock_pools (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES __tm2_schema__.products(id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    stock_unit text NOT NULL CHECK (stock_unit IN ('bed_night', 'item_day', 'item')),
    quantity integer NOT NULL CHECK (quantity >= 0),
    UNIQUE (product_id, id)
);

CREATE TABLE __tm2_schema__.variants (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES __tm2_schema__.products(id),
    stock_pool_id bigint,
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    data jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(data) = 'object'),
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    charge_unit text NOT NULL CHECK (charge_unit IN ('night', 'day', 'once', 'membership_term')),
    stock_code text NOT NULL CHECK (btrim(stock_code) <> ''),
    retired_at timestamptz,
    UNIQUE (product_id, id),
    FOREIGN KEY (product_id, stock_pool_id) REFERENCES __tm2_schema__.stock_pools(product_id, id),
    CHECK ((charge_unit = 'membership_term') = (stock_pool_id IS NULL))
);

-- Explicit eligibility combinations prevent two active rates for the same offer.
CREATE TABLE __tm2_schema__.variant_rates (
    product_id bigint NOT NULL,
    variant_id bigint NOT NULL,
    age_group_id integer NOT NULL REFERENCES __tm2_schema__.age_ranges(age_group_id),
    is_member boolean NOT NULL,
    PRIMARY KEY (product_id, age_group_id, is_member),
    FOREIGN KEY (product_id, variant_id) REFERENCES __tm2_schema__.variants(product_id, id)
);

CREATE TABLE __tm2_schema__.questionnaires (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    draft_questions jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(draft_questions) = 'array'),
    retired_at timestamptz,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0)
);

CREATE TABLE __tm2_schema__.questionnaire_revisions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    questionnaire_id bigint NOT NULL REFERENCES __tm2_schema__.questionnaires(id),
    revision integer NOT NULL CHECK (revision > 0),
    questions jsonb NOT NULL CHECK (jsonb_typeof(questions) = 'array'),
    published_at timestamptz NOT NULL DEFAULT now(),
    published_by integer NOT NULL REFERENCES st_users(id),
    UNIQUE (questionnaire_id, revision)
);

CREATE TABLE __tm2_schema__.events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    leader_user_id integer NOT NULL REFERENCES st_users(id),
    committee_group_id integer NOT NULL REFERENCES st_group(id),
    questionnaire_revision_id bigint REFERENCES __tm2_schema__.questionnaire_revisions(id),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
    time_zone text NOT NULL CHECK (btrim(time_zone) <> ''),
    booking_opens_at timestamptz NOT NULL,
    booking_closes_at timestamptz NOT NULL,
    cancellation_cutoff_at timestamptz NOT NULL,
    cancellation_penalty_bps integer NOT NULL DEFAULT 0 CHECK (cancellation_penalty_bps BETWEEN 0 AND 10000),
    state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'published', 'cancelled')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    CHECK (booking_opens_at < booking_closes_at AND booking_closes_at <= starts_at),
    CHECK (cancellation_cutoff_at <= starts_at),
    CHECK (state <> 'published' OR questionnaire_revision_id IS NOT NULL)
);

CREATE TABLE __tm2_schema__.event_products (
    event_id bigint NOT NULL REFERENCES __tm2_schema__.events(id),
    product_id bigint NOT NULL REFERENCES __tm2_schema__.products(id),
    required_per_participant boolean NOT NULL DEFAULT true,
    PRIMARY KEY (event_id, product_id)
);

CREATE TABLE __tm2_schema__.event_variants (
    event_id bigint NOT NULL,
    product_id bigint NOT NULL,
    variant_id bigint NOT NULL,
    PRIMARY KEY (event_id, product_id, variant_id),
    FOREIGN KEY (event_id, product_id) REFERENCES __tm2_schema__.event_products(event_id, product_id),
    FOREIGN KEY (product_id, variant_id) REFERENCES __tm2_schema__.variants(product_id, id)
);

-- One row per exclusive product/day across all variants. The booking service
-- locks the product before changing these rows or claiming physical stock.
CREATE TABLE __tm2_schema__.event_reserved_dates (
    product_id bigint NOT NULL,
    use_date date NOT NULL,
    event_id bigint NOT NULL,
    PRIMARY KEY (product_id, use_date),
    FOREIGN KEY (event_id, product_id) REFERENCES __tm2_schema__.event_products(event_id, product_id)
);

CREATE TABLE __tm2_schema__.bookings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_user_id integer NOT NULL REFERENCES st_users(id),
    event_id bigint REFERENCES __tm2_schema__.events(id),
    questionnaire_revision_id bigint REFERENCES __tm2_schema__.questionnaire_revisions(id),
    start_date date NOT NULL,
    end_date date NOT NULL CHECK (end_date > start_date),
    state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'held', 'confirmed', 'cancelled')),
    hold_expires_at timestamptz,
    cancellation_cutoff_at timestamptz,
    cancellation_penalty_bps integer CHECK (cancellation_penalty_bps BETWEEN 0 AND 10000),
    created_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    CHECK ((state = 'held') = (hold_expires_at IS NOT NULL)),
    CHECK (event_id IS NOT NULL OR (questionnaire_revision_id IS NULL
        AND cancellation_cutoff_at IS NULL AND cancellation_penalty_bps IS NULL)),
    CHECK (event_id IS NULL OR state = 'draft' OR (questionnaire_revision_id IS NOT NULL
        AND cancellation_cutoff_at IS NOT NULL AND cancellation_penalty_bps IS NOT NULL)),
    UNIQUE (id, questionnaire_revision_id)
);
CREATE INDEX ON __tm2_schema__.bookings (owner_user_id, id);
CREATE INDEX ON __tm2_schema__.bookings (event_id);
CREATE INDEX ON __tm2_schema__.bookings (hold_expires_at) WHERE state = 'held';

CREATE TABLE __tm2_schema__.participants (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    booking_id bigint NOT NULL REFERENCES __tm2_schema__.bookings(id),
    user_id integer REFERENCES st_users(id),
    display_name text NOT NULL CHECK (btrim(display_name) <> ''),
    guest_birth_date date,
    eligibility_date date,
    age_group_id integer REFERENCES __tm2_schema__.age_ranges(age_group_id),
    member_rate_eligible boolean,
    cancelled_at timestamptz,
    UNIQUE (booking_id, id),
    CHECK (user_id IS NULL OR guest_birth_date IS NULL),
    CHECK (user_id IS NOT NULL OR member_rate_eligible IS DISTINCT FROM true)
);
CREATE UNIQUE INDEX ON __tm2_schema__.participants (booking_id, user_id)
    WHERE user_id IS NOT NULL AND cancelled_at IS NULL;

-- Date bounds are half-open. A single night or day has end = start + 1.
CREATE TABLE __tm2_schema__.booking_lines (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    booking_id bigint NOT NULL REFERENCES __tm2_schema__.bookings(id),
    participant_id bigint,
    product_id bigint NOT NULL,
    variant_id bigint NOT NULL,
    stock_pool_id bigint,
    start_date date NOT NULL,
    end_date date NOT NULL CHECK (end_date > start_date),
    quantity integer NOT NULL CHECK (quantity > 0),
    charge_unit text NOT NULL CHECK (charge_unit IN ('night', 'day', 'once', 'membership_term')),
    charged_units integer NOT NULL CHECK (charged_units > 0),
    unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    FOREIGN KEY (booking_id, participant_id) REFERENCES __tm2_schema__.participants(booking_id, id),
    FOREIGN KEY (product_id, variant_id) REFERENCES __tm2_schema__.variants(product_id, id),
    FOREIGN KEY (product_id, stock_pool_id) REFERENCES __tm2_schema__.stock_pools(product_id, id),
    CHECK ((charge_unit = 'membership_term') = (stock_pool_id IS NULL)),
    CHECK (participant_id IS NULL OR quantity = 1),
    CHECK (charged_units = CASE WHEN charge_unit IN ('night', 'day') THEN end_date - start_date ELSE 1 END)
);
CREATE INDEX ON __tm2_schema__.booking_lines (booking_id);
CREATE INDEX ON __tm2_schema__.booking_lines (stock_pool_id, start_date, end_date) WHERE stock_pool_id IS NOT NULL;
CREATE UNIQUE INDEX ON __tm2_schema__.booking_lines (participant_id, product_id) WHERE participant_id IS NOT NULL;

CREATE TABLE __tm2_schema__.participant_answers (
    participant_id bigint PRIMARY KEY,
    booking_id bigint NOT NULL,
    questionnaire_revision_id bigint NOT NULL,
    answers jsonb NOT NULL CHECK (jsonb_typeof(answers) = 'object'),
    submitted_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (booking_id, participant_id) REFERENCES __tm2_schema__.participants(booking_id, id),
    FOREIGN KEY (booking_id, questionnaire_revision_id)
        REFERENCES __tm2_schema__.bookings(id, questionnaire_revision_id)
);

CREATE TABLE __tm2_schema__.answer_access_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    participant_id bigint NOT NULL REFERENCES __tm2_schema__.participants(id),
    actor_user_id integer NOT NULL REFERENCES st_users(id),
    accessed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE __tm2_schema__.participant_cancellations (
    participant_id bigint PRIMARY KEY,
    booking_id bigint NOT NULL,
    cancelled_by integer NOT NULL REFERENCES st_users(id),
    cancelled_at timestamptz NOT NULL DEFAULT now(),
    paid_minor bigint NOT NULL CHECK (paid_minor >= 0),
    penalty_minor bigint NOT NULL CHECK (penalty_minor BETWEEN 0 AND paid_minor),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    UNIQUE (booking_id, participant_id, currency),
    FOREIGN KEY (booking_id, participant_id) REFERENCES __tm2_schema__.participants(booking_id, id)
);

CREATE TABLE __tm2_schema__.payments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    booking_id bigint NOT NULL REFERENCES __tm2_schema__.bookings(id),
    provider text NOT NULL,
    provider_reference text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    received_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_reference),
    UNIQUE (booking_id, id, currency)
);

CREATE TABLE __tm2_schema__.refunds (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    booking_id bigint NOT NULL,
    participant_id bigint NOT NULL,
    payment_id bigint NOT NULL,
    currency text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'submitted', 'succeeded', 'failed')),
    idempotency_key text NOT NULL UNIQUE,
    provider_reference text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (participant_id, payment_id),
    UNIQUE (payment_id, provider_reference),
    FOREIGN KEY (booking_id, participant_id, currency)
        REFERENCES __tm2_schema__.participant_cancellations(booking_id, participant_id, currency),
    FOREIGN KEY (booking_id, payment_id, currency) REFERENCES __tm2_schema__.payments(booking_id, id, currency)
);

-- Application transactions must enforce stock counts, direct-booking exclusion,
-- allowed variants, date containment, eligibility and required answers. The
-- ledger must serialize payment allocation and enforce aggregate refund limits.
-- Response access (assigned leader until event end, committee after event end)
-- belongs in the authorized service, which must also write answer_access_log.
$ddl$, '__tm2_schema__', quote_ident(tm2_namespace));
END
$migration$;
