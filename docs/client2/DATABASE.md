# Client2 database cutover

Client2 uses one PostgreSQL application schema. The default is `public`.
Existing isolated installations keep their configured schema. The API and
migrations must select the same schema. Client1's original branch requires
its own pre-cutover database.

## Record ownership and names

| Source through 0082 | After 0084 | Use |
| --- | --- | --- |
| Shared `st_*` and `et_*` | Unchanged | Users, sessions, permissions and approved lookups |
| Original `at_trips`, `at_bookings`, `at_payments`, `at_refunds` and related tables | Unchanged | Original bookings, pending operations and financial history |
| `tm2.events`, `tm2.bookings`, `tm2.payments` and related tables | `at_tm2_events`, `at_tm2_bookings`, `at_tm2_payments` and other `at_tm2_*` | New trips, catalogue, hire, membership and bookings |
| `booking_v2.*` if present | `trial_*` with the original table name appended | Restricted historical experiment, including its original trip and order IDs |

Original trips have no reliable equivalent for an event's committee, booking
window, time zone, published questionnaire and stock reservations. Retain them
in place. The same numeric ID can refer to different trips. Use the source and
ID together for exports and reconciliation. Keep previously charged bookings,
vouchers, refunds and answers linked to their original ledger and revisions.
Do not generate replacement charges or publish archived events.

**Previous records** uses the existing paginated GET endpoints. Personal
bookings use `myBookings`, the trip list requires any-scope `trips`,
and the full booking list requires any-scope `bookings`. Payment and refund
summaries each require the corresponding any-scope GET permission. The page is
read-only. Historical finance actions and legacy editing follow the separate
[replacement plan](ROADMAP.md). Trial records have no application route.

## Phase 2

Apply 0085, 0086 and 0087 in order with the matching migration tool and API.
Keep the application offline until runtime grants have been refreshed and
verified. Each migration has a separate transaction. An older API must use
its own pre-cutover database.

| Concern | Canonical storage | What remains separate |
| --- | --- | --- |
| Trips and events | New trips use `at_tm2_events`. Each occurrence is an independent event. | Original `at_trips` retains its dates, costs and bookings. No event is inferred from a matching ID. |
| Prices | `at_cost_groups` and `at_fee_rates` share typed schedules and exact amounts. | Original prices use NZD per participant-day. Product prices are selected by stock code within the schedule. |
| Membership | `st_membership_policy` identifies the member status. `is_member_on` requires that status plus current coverage or an unrevoked paid term on the requested date. | Cycles, approval, pro rata calculation and settled purchases retain their own rules. No membership is granted by migration. |
| Stock | `at_tm2_products`, `at_tm2_product_variants` and `at_tm2_stock_pools` serve direct and event bookings. | A membership requires no pool. Nights require bed-nights, days require item-days and single charges require items. Pool capacity is shared across variants. |
| Eligibility | `at_tm2_variant_eligibility` selects a variant for each product, age band and membership choice. | The fee register stores the unit price once. `not_applicable` excludes a direct lookup on a product rate. |
| Ledger and questionnaires | Keep each source, ID, charged line and revision together. | Original and new payments, refunds, attempts and answers have different history and retention obligations. |

### Upgrade checks

0085 keeps the original keys and versions. It compares participant counts,
matched prices and trip base amounts before committing. It compares every
catalogue price, currency and unit before removing duplicate price columns.
Existing membership, trip and equipment API shapes are unchanged. Four
compatibility views expose the old column names. The two original trip
pricing views allow only trip rows. The variant insert trigger writes a
typed schedule, rate and stock assignment within the caller's transaction.
The eligibility view keeps its existing unique per-product combinations.

Preflight existing data for duplicate stock codes within a fee type, orphan
lookup IDs, mismatched stock units and invalid prices. These stop the upgrade.
0086 accepts a unique Member label or the older Yes/No pair. An unknown or
ambiguous member status requires operator review. Gaps in paid terms stay
uncovered. A status label edit after migration leaves the mapping intact.

0087 names constraints, indexes and owned sequences after their current
tables. Long names get a deterministic suffix. Existing table and column
names that serve other workflows stay stable. New prices use `cost_group_id`,
`age_group_id`, `created_at`, `modified_at` and exact `amount_minor`.
Preserve explicit units and event time zones.

Run [the Phase 2 comparison](../../scripts/verify-client2-fees.sql) with
`psql -X -Atq` on the paused 0084 source and upgraded copy. Compare outputs
privately. Stop on differences. Do not run the older namespace-only comparison
against the new physical table names.

### Retirement inventory

- Retain the four views `at_trip_cost_groups`, `at_trip_costs`,
  `at_tm2_variants` and `at_tm2_variant_rates`. Active callers still use them.
- The 23 `trial_*` tables and two trial routines on upgraded installations
  are outside the current API. The published-rate trigger remains attached.
  Keep the archive and verify external consumers before considering removal.
- The adopted database also contains `vt_trips`, `vj_execute_dynamic_query`
  and `vj_execute_multiple_queries`. No current Go callers were identified.
  Review reports and external dependencies before retiring any of these.
- Original provider callbacks, vouchers, pricing, user sessions and
  questionnaires still have operational dependencies. Keep them intact.

## Phase 3

Migration 0088 converts the original trip, booking, participant, payment,
refund and questionnaire revision references into a read-only history model
in the same schema. `at_tm2_history_import` records the cutover in one
transaction. Keys such as `legacy:booking:42` cannot collide with a new
booking numbered 42. The register holds source and parent references,
revision IDs, dates, normalized states, amounts and review reasons. It omits
contact details, answers and payment provider credentials. The runtime role
has no access to this register. A fresh installation captures only records
already present when 0088 runs.

The API reads `vt_tm2_history_events` and `vt_tm2_history_bookings` with
the caller's database privileges. These views track current ownership,
status and recorded amounts even if an original payment callback arrives
later. The register is a fixed snapshot. Never use it to authorize a read or
as a second ledger. The original records retain their full timestamps,
questionnaires, answer archives and financial associations. The retired
`trial_*` experiment remains offline.

Client2 displays this history in **My bookings**, **Manage trips** and
**Previous records**. The personal list always uses the session account.
Participant names require the corresponding bookingPeople read scope.
Club-wide bookings, trips, payments and refunds each require their own
any-scope read permission. Opening a historical entry cannot create live
inventory, an event, a booking, a charge, a refund or a new answer.

Keep the original decimal value. Convert to minor units only for explicit
NZD amounts representable exactly as nonnegative bigint cents. Never infer
a missing price from a receipt, paid percentage or current fee. Surface
missing currencies, absent prices and questionable dates for review. The
following owner-only checks report counts without personal data.

```sql
SELECT kind, count(*) FROM at_tm2_history_import GROUP BY kind ORDER BY kind;
SELECT kind, reason, count(*)
FROM at_tm2_history_import, unnest(review_reasons) reason
GROUP BY kind, reason ORDER BY kind, reason;
```

Pause writers before copying 0087. Migrate the restored copy with the
matching tool, refresh the runtime grants and check them. The migration
locks the six sources for conversion and rejects differences in counts or
original amounts. Run [the history comparison](../../scripts/verify-client2-history.sql)
as owner using `psql -X -qAt` on both paused databases and compare privately.
Every pre-existing table, view, sequence and aggregate must match. Review
any flagged records without altering their source values. Follow the
operator checks below for cutover and rollback.

## Phase 4

Migration 0089 adds the securityAudit resource and grants the protected
SysAdmin group GET with any scope on securityAudit and operations. Existing
operations grants are retained. A pre-existing resource named securityAudit,
an ambiguous lookup or a missing required definition blocks migration.
The security audit trigger records grant additions. No change to the
database runtime role is required beyond its existing read privileges.

Pause writers and restore an 0088 backup into a separate database. Record
the source maximum IDs for et_resource, st_group_resource and at_security_audit.
Apply the migration and check runtime access with the matching image.
Run [the administration comparison](../../scripts/verify-client2-admin.sql)
on both copies with the same source values supplied as psql variables
`resource_max`, `grant_max` and `audit_max`. Check equality, then verify the
new resource, any missing grants, their audit events and the 0089 ledger
entry. Only those three record sequences may advance. Keep both databases
until the operator checks and rollback window below are complete.

## Phase 5

Migration 0090 adds applications and a separate pricing setting in the application schema.
It creates two resources, eight any-scope administration grants and their audit events.
Applications start empty. The single pricing row defaults to off. No membership cycle,
fee, term, payment or booking is created or rewritten. Existing purchases can still
settle, expire or be recovered. A trigger requires an approved application before any
new purchase can commit. The offer query now includes accounts with no matching
legacy status row and still uses is_member_on to determine eligibility.

Coordinate the API, Client2 and runtime grant refresh. With writers stopped, restore
the 0089 backup to a separate candidate and use the [membership comparison](../../scripts/verify-client2-membership.sql)
on both copies with the source maxima described for Phase 4. Check equality of
all previous records and unaffected sequences. Verify the 0090 ledger entry,
new resources, grants, audit events and default setting separately. Test new
purchases on a disposable installation. Preserve the original for rollback.

## Phase 6

Apply 0091 and 0092 in order during a coordinated API cutover. The first
adds trip fields, volunteers and reservation checks in the application schema.
Existing events retain their leaders, dates and committees. No trip is
automatically advertised. The second adds in-app changes and replies. Neither
migration converts bookings or recalculates prices. Refresh the runtime role
with `tm-migrate -grant-role` and verify with `-check-runtime`. Application
grants and sessions are unchanged.

Stop writes and preserve a 0090 backup. Restore it into a separate database,
migrate the copy and compare [the verification query](../../scripts/verify-client2-trips.sql)
on both databases with `psql -X -Atq`. Confirm matching old rows, sequence
positions and financial totals. Check the two new migration entries, empty
volunteer, update and reply tables, and default values for new event columns.
Point the matching API and Client2 build at the copy only after checks pass.
Keep the old database, UI and image together for rollback. If writes have
resumed, reconcile them before switching back.

### Booking policy and membership fees

0093 adds a single booking policy row and supports a draft opening at publication.
0094 makes existing age-based membership fees available for joining and renewal.
Existing dates, fee amounts, approvals, paid terms and trip pricing stay intact.
For a cutover from 0092, use the same backup and restore sequence. Add
`-v from0092=true` to both comparison commands. Confirm the new policy opens
bookings at publication, closes them five days before the trip and sets the
cancellation cutoff five days before the trip. Check both new ledger entries,
runtime privileges and offer counts. Keep rollback copies of the old release.

Migration 0095 adds the default late cancellation penalty to the policy.
Start with 0 basis points and preserve all existing trips and booking terms.
For an upgrade from 0094, use `-v from0094=true` with the comparison query
on both databases. Check the new ledger entry and the initial zero percentage
separately. Refresh the runtime role for the new policy column before startup.

Migration 0096 requires a coordinated API and database cutover. Keep a backup and
the matching 0095 image. Apply to a copy first and verify the registered keys,
the 20 required SysAdmin grants, and the active administrator using the candidate
runtime role. Compare [the verification query](../../scripts/verify-client2-trips.sql)
with `-v from0095=true` on the paused source and migrated copy. No grants,
bookings or financial records are rewritten on upgrade. Missing references,
ambiguous names and missing required permissions require owner review. Do not
seed fresh templates over an existing installation.

## Migration and permissions

- Fresh installs still use `tm-migrate -fresh-baseline`. The historical chain
  creates the temporary TM2 namespace and then moves its objects. Fresh
  installs never create the trial tables. Keep 0043–0061 reserved.
- 0083 moves the 26 TM2 tables, 52 routines and, where present, the complete
  retired experiment. Associated indexes, owned sequences, triggers and
  constraints retain their identities and names. Empty namespaces are removed
  with RESTRICT. A conflict, incomplete archive, unexpected owner or remaining
  object stops that migration. Investigate differences before retrying.
- 0084 gives the questionnaire insert an explicit alias. Run through 0096
  before starting the API. No compatibility floor is declared.
- The runtime has direct SELECT on events, questionnaires, questionnaire
  revisions and membership cycles, plus INSERT on cycles. The identity
  sequences need no runtime grant. Applications support select, insert and decision updates.
  Pricing supports reads and versioned updates. Only the listed TM2 entry points
  are callable. Internal functions and the trial archive must remain
  inaccessible. Never grant blanket access on the schema.
- Phase 4 adds one security read route and optional delete preconditions.
  Cookie settings and Stripe metadata are unchanged.

## Operator checks

1. Review [release operations](../release-operations.md). Build the candidate
   image and exercise fresh install and populated upgrade tests on disposable
   PostgreSQL. Check for external consumers using the old schema names.
2. Pause writers, workers and callback processing. Make a restricted full
   backup and verify restoration into an isolated database. Retain roles and
   grants. Keep a single active writer and payment processor.
3. Use the candidate's `tm-migrate -grant-role <runtime-role>` with the
   migration owner. For the initial install add `-fresh-baseline`. Run
   `tm-migrate -check-runtime` with the actual API credentials. Keep the API
   offline until both checks succeed.
4. For the earlier 0082 to 0084 move only, with both databases paused, run
   [the 0082 to 0084 comparison script](../../scripts/verify-client2-consolidation.sql)
   using `psql -X -Atq` as the owner on each database. Compare outputs
   privately. The script targets the default schema, fingerprints each
   table including duplicate rows and compares sequence state and constraint
   counts. Only ledger entries through 0082 are compared. For large databases,
   budget for a full read and sorting. Check for a matching original balance
   and unchanged payment, refund, voucher and questionnaire relationships.
5. For the development Compose overlay select the copy with
   `TM_CLIENT2_DB_NAME`. Leave `TM_API_DATA_SOURCE` unset when using DB_*
   settings. Recreate only the API service with the matching image and
   `docker-compose.client2.yml`. Check readiness, `tm-operations-check`,
   `/client2/`, `/client2/history` and denied access for signed-out users.
6. Before writes resume, rollback can switch back to the original database
   and matching API together. After new writes, pause again and reconcile
   payments, callbacks and other changes before any switch. Never restore
   stale financial data over current records.

No table purge is part of this cutover. Retire an original operation only
after its remaining bookings, vouchers, financial obligations and external
consumers have been reviewed.
