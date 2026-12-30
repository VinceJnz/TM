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

## Migration and permissions

- Fresh installs still use `tm-migrate -fresh-baseline`. The historical chain
  creates the temporary TM2 namespace and then moves its objects. Fresh
  installs never create the trial tables. Keep 0043–0061 reserved.
- 0083 moves the 26 TM2 tables, 52 routines and, where present, the complete
  retired experiment. Associated indexes, owned sequences, triggers and
  constraints retain their identities and names. Empty namespaces are removed
  with RESTRICT. A conflict, incomplete archive, unexpected owner or remaining
  object stops that migration. Investigate differences before retrying.
- 0084 gives the questionnaire insert an explicit alias. Run through 0084
  before starting the API. No compatibility floor is declared.
- The runtime has direct SELECT on events, questionnaires, questionnaire
  revisions and membership cycles, plus INSERT on cycles. The identity
  sequence needs no runtime grant. Only the 41 listed TM2 entry points
  are callable. Eleven internal functions and the trial archive must remain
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
4. With the original and candidate still paused, run
   [the comparison script](../../scripts/verify-client2-consolidation.sql)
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
