# API contracts

## Trip planning

All paths below start with `/tm2`. Use the configured API prefix and session cookie. Collections use the existing pagination headers. No new application grants are needed.

| Method and path | Access and effect |
| --- | --- |
| GET `events/admin`, `events/admin/choices`, `events/admin/{id}/volunteers` | Any-scope `tm2Events` GET. Includes trip settings, available choices and the separate volunteer list for a draft. Leader eligibility depends on the trip date. |
| POST `events/admin`, `events/admin/{id}/edit` | Any-scope `tm2Events` POST. Send the full draft. Include the current version on edits. |
| POST `events/admin/{id}/advertise`, `/unlist`, `/cancel` under the same event | Any-scope `tm2Events` POST with `version`. Advertising needs a future start, location and type. A trip with bookings cannot be cancelled here. |
| POST `events/admin/batch` | Any-scope `tm2Events` POST. Send `rows` and `commit` (default false). Each result has a status and a successful creation includes its independent ID. |
| GET `trip-notices` | `tm2Bookings` GET. Scheduled advertisements and the caller's own volunteer flag. Advertised trips stay listed until bookings open. |
| POST `trip-notices/{id}/volunteer` | `tm2Bookings` POST. Pass `interested` for the session account. Volunteers need membership today or at the trip start. |
| GET `trip-updates`, `trip-updates/leading` | `tm2Bookings` GET. Return changes visible to the caller and the booked trips they lead, respectively, until the trip ends. |
| POST `trip-updates/{id}` | `tm2Bookings` POST. The assigned leader sends `action=notify`, `version` and `details` for the event. A recipient sends `action=accept` or `action=withdraw` with `update_id` once per notice. |

Event administrator choices include `booking_policy`. POST `events/admin/booking-policy` with the current `version`, `open_days`, `close_days` and `cutoff_days` under any-scope `tm2Events` POST. Use calendar days before departure from 0 to 3660. Opening must precede closing. A null `open_days` means opening on publication. An explicit null `booking_opens_at` on a draft selects this behavior. Existing timestamp values retain their meaning.

The policy also includes `cancellation_penalty_bps` as an integer from 0 to 10000. Each 100 basis points equals 1%. A date-only policy update retains the previous rate. New trips inherit the policy when no penalty is supplied, including during batch creation. Edits that omit this field keep the trip's saved rate. An explicit 0 waives the penalty between cutoff and departure.

Draft fields include `location`, `trip_type_id`, optional `capacity`, `planning_group_id` and `leader_user_id`. Supply a planning group or eligible named leader. The required `committee_group_id` remains separate. Product reservation accepts a version and increments it on success. Client2 supplies it. Booking publication requires an eligible leader, location, trip type, a required dated product, active questionnaire revision and valid booking window. Version conflicts return HTTP 409 with `stale_record`.

A batch accepts 1 to 100 rows, up to 64 KiB each and 2 MiB total. Preview writes nothing. Submit only confirmed rows for creation. Each row is rechecked independently for bad inputs, duplicates, assignment and leader overlaps. After an interrupted request, preview again before retrying. A leader notice replaces the description and records one reply slot per booking owner or linked participant in a single transaction. Only the leader sees withdrawal names. A request does not cancel a booking or initiate a refund.

## Club membership

Joining and renewal use the same published age-based fees. Membership offers ignore the legacy membership flag on membership products. Product visibility, covered dates, cycle checks, approval and payment rules still apply.

All paths below use the configured API prefix and a signed-in session.
Collections return arrays with the usual pagination headers. Offers use offset pagination.
Dates are club-local ISO calendar dates with exclusive end dates. NZD amounts use integer cents.

| Method and path | Capability | Behaviour |
|---|---|---|
| GET `/tm2/membership-summary?on=YYYY-MM-DD` | tm2MembershipOffers | Current active status, inclusive covered_until and eligibility for the requested date or today |
| GET `/tm2/membership-history` | tm2MembershipOffers | Own unexpired purchase records and state, excluding provider identifiers |
| GET or POST `/tm2/membership-applications` | tm2MembershipOffers | Own history or submit cycle_id for a currently available offer. Returns 201 with id |
| GET `/tm2/membership-approvals` | tm2MembershipApprovals | Review applications with account names, IDs, dates and decisions |
| POST `/tm2/membership-approvals/{id}` | tm2MembershipApprovals | Decide a pending application using version, status (approved or declined) and reason of at most 500 characters. Required for declines |
| GET or PUT `/tm2/membership-policy` | tm2MembershipPolicy | Read or replace same_checkout using the current version |

The offers resource always uses the session account. Reviews and policy require
any scope for the method. Decisions and policy updates return 204 or 409
`stale_record` on a version conflict. The applicant cannot decide their own request.
Checkout preserves its existing request and result shapes. A new purchase without
approval returns 409 `membership_approval_required`. Card checkout returns to
`/client2/membership`. Payment status is authoritative only after server verification.

## Security administration

`GET /securityAudit?limit=25&before=0` requires the securityAudit GET
capability with any scope. Rows are ordered by descending audit ID.
Use the opaque decimal string from X-Next-Cursor as before. An absent
cursor indicates the final page. Limits range from 1 to 100. Audit IDs
and user actor IDs are decimal strings. Other actors have a null actor ID.
Only approved resource and action names are returned. Responses carry
`Cache-Control: no-store`.

For DELETE on securityGroup, securityGroupResource and securityUserGroup
records, Client2 passes `?version=<positive integer>`. The write transaction
checks that version. A stale or already removed record returns 409 with
`stale_record`. Invalid or repeated versions return 400. An omitted version
retains legacy behaviour. Group references, protected groups and the last
administrator checks continue to apply.

## Generated contracts

The payment/refund path uses server write DTOs as its source of mutable fields.
From api-server, run `go run ./cmd/contracts` after an intentional contract
change. Commit the generated frontend DTOs and `contracts/finance.openapi.json`.
Use `go run ./cmd/contracts -check` to detect drift without modifying files.
Both local release verification and CI enforce this check.

The OpenAPI 3.1 document describes finance paths relative to the runtime API
prefix, session authentication, read arrays, write fields, and provider-record
conflicts. Browser finance views share generated DTOs and an API adapter that
propagates failed writes. Money is authoritative and exact on the server;
browser numeric fields remain display/input values for compatibility.

Payment and refund handlers delegate reads to SQL-only `modelMethods/payments`
and `modelMethods/refunds` stores. The handlers own HTTP validation, permission
checks and pagination headers; stores receive request contexts and return data
or errors. Financial writes remain transactional commands in `paymentLedger`,
with provider orchestration in the checkout service. Shared route-ID parsing
does not perform database access. This separation preserves existing routes,
JSON fields, array responses, and offset/cursor navigation.

Generated contracts now also cover bookings, My Bookings, trips and the Trip List
participant report. Those views share generated read DTOs; booking/trip write
projections include only fields accepted by explicit server write DTOs. Decimal
JSON strings and nullable fields keep their existing wire representations. The
legacy finance-named output files now contain these resource contracts as well.
The schema describes pagination, nested trip-booking reads, report reads and
required finance correction headers. Extend this generator when migrating other
resources rather than maintaining another handwritten schema.

Pricing now follows the same pattern: TripCostDTO, TripCostGroupDTO and explicit
write contracts are generated from server types. Both pricing views use those
types, excluding IDs, timestamps and joined display fields from writes. Server
amounts use exact decimals while preserving the existing JSON number contract.
Service/handler regressions validate rejected amounts, references, any-scope
access and deletion conflicts; client tests verify nullable display fields and
the actual mutable-field projection. Legacy resources outside this migration
remain outside the generated contract coverage.

Security group, grant and membership views share generated read/write DTOs.
Their PUT schemas require the version returned on reads and describe the
`409 stale_record` response for missing or stale versions. POST still returns the
created ID and the database starts versions at 1. Their schemas also specify required positive IDs, supported scopes and permission
resources. Pricing metadata includes description lengths and currency bounds.
Generated operations include validation/conflict/dependency responses; legacy
plain-text errors remain represented alongside structured errors. Behavioral
tests compare security handler validation and read-array contracts with generated
metadata. The generator does not replace database/reference or multi-step domain
validation. Extend metadata and behavioral tests with each resource migration.

For voucher and group booking edits, PUT requires the version from the most
recent read. A missing or stale version returns HTTP 409 with error code
stale_record. Creation ignores the version and the database starts it at 1.
Existing response shapes are preserved with an additional version field.
