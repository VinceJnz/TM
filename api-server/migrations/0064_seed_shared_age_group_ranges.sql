-- Use the boundaries from models.AgeGroupMatches. At an adjacent boundary,
-- the birthday belongs to the older band. "Life" is not an exclusive age band.
WITH defaults(label, age) AS (
    VALUES ('infant', '[0,1)'::int4range),
           ('toddler', '[1,3)'::int4range),
           ('child', '[3,12)'::int4range),
           ('youth', '[12,18)'::int4range),
           ('adult', '[18,65)'::int4range),
           ('senior', '[65,151)'::int4range)
)
UPDATE et_user_age_groups AS age_group
SET age = defaults.age
FROM defaults
WHERE lower(btrim(age_group.age_group)) = defaults.label
  AND age_group.age IS NULL
  AND 1 = (
      SELECT count(*) FROM et_user_age_groups AS same_label
      WHERE lower(btrim(same_label.age_group)) = defaults.label
  )
  AND NOT EXISTS (
      SELECT 1 FROM et_user_age_groups AS configured
      WHERE configured.age && defaults.age
  );
