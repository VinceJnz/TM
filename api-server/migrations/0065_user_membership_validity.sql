-- The same date range drives event-date eligibility for every TM2 booking.
ALTER TABLE st_users
    ADD COLUMN membership_validity daterange,
    ADD CONSTRAINT st_users_membership_validity_bounds CHECK (
        membership_validity IS NULL OR (
            NOT isempty(membership_validity)
            AND NOT lower_inf(membership_validity)
            AND NOT upper_inf(membership_validity)
            AND isfinite(lower(membership_validity))
            AND isfinite(upper(membership_validity))
        )
    );

COMMENT ON COLUMN st_users.membership_validity IS
    'Membership dates in [start, end) form. NULL means no dated membership is recorded.';
