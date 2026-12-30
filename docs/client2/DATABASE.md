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

## Migration and permissions

- Fresh installs still use `tm-migrate -fresh-baseline`. The historical chain
  creates the temporary TM2 namespace and then moves its objects. Fresh
  installs never create the trial tables. Keep 0043–0061 reserved.
- 0083 moves the 26 TM2 tables, 52 routines and, where present, the complete
  retired experiment. Associated indexes, owned sequences, triggers and
  constraints retain their identities and names. Empty namespaces are removed
  with RESTRICT. A conflict, incomplete archive, unexpected owner or remaining
  object stops that migration. Investigate differences before retrying.
- 0084 gives the questionnaire insert an explicit alias. Run through 0087
  before starting the API. No compatibility floor is declared.
- The runtime has direct SELECT on events, questionnaires, questionnaire
  revisions and membership cycles, plus INSERT on cycles. The identity
  sequence needs no runtime grant. Only the 41 listed TM2 entry points
  are callable. Fifteen internal functions and the trial archive must remain
  inaccessible. Never grant blanket access on the schema.
- Existing API routes, security group capabilities, cookie settings and
  Stripe metadata are unchanged.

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
