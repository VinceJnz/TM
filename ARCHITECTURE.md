# Trip Manager architecture and decision guide

Last reviewed: **23 November 2026**. Source checkpoint: `23bcf5e` on
`codex/project-improvements`.

This is the primary architecture handoff for future project sessions. It describes
implemented behavior, accepted decisions and known limitations. Read [AGENTS.md](AGENTS.md)
for development instructions. Source code and migration history take precedence
if this guide drifts; update the guide when resolving that drift.

## Quick context for a new session

- The **layered Go monolith** serves the current Go/TinyGo WASM client (`client1/`)
  and uses PostgreSQL. The owner approved a [Vue replacement](#client2-web-application)
  with the required Go API changes. Development has started. Cutover is pending.
- HTTP handlers own transport; stores own SQL; services coordinate business rules
  and transactions. Read-only handlers may call a store directly.
- Ordinary resources have largely migrated to stores/services. Authentication
  handlers and tests use the authentication service and store.
- Checkout/refunds already use services, gateways and transactional ledger commands.
  Do not move their writes into generic CRUD.
- Authorization is a **resource + HTTP method + access scope** grant through groups.
  UI visibility is not authorization, and `own` is not interchangeable with `any`.
- Default API/Compose builds compile fresh WASM from source. An explicit
  `CLIENT_IMAGE` override deliberately selects a prebuilt artifact.
- Voucher migrations **0030** and **0031** add vouchers, redemptions and checkout
  cutoff snapshots. **0032** adds edit versions to vouchers and group bookings.
  Check the target migration ledger and runtime grants before replacing an API image.
- No guide or historical verification record authorizes live migrations, deployment,
  data changes or external provider calls. Follow the current user's authorization.

## 1. Components and dependency direction

```mermaid
flowchart LR
    Browser[Go / TinyGo WASM] --> HTTP[Go HTTP handlers and middleware]
    HTTP --> Services[Application services]
    HTTP --> Stores[Read-only resource queries]
    Services --> Stores
    Services --> Ledger[Transactional financial commands]
    Stores --> DB[(PostgreSQL)]
    Ledger --> DB
    Services --> Gateways[Stripe / Gmail / Google OAuth gateways]
```

This diagram shows responsibilities, not separate deployed services. Background
notification and payment-recovery workers run within the API process and use
durable database state.

| Location | Responsibility / starting point |
|---|---|
| [`api-server/main.go`](api-server/main.go) | API composition, router construction and HTTP/TLS server startup |
| [`api-server/app/appCore/`](api-server/app/appCore/) | Settings, dependency initialization, DB pool, integration availability and worker lifecycle |
| [`api-server/localHandlers/`](api-server/localHandlers/) | Routing, authentication/capability middleware, request decoding and response mapping |
| [`api-server/app/services/`](api-server/app/services/) | Account, authentication, booking, trip, pricing, security, notification, checkout and finance workflows |
| [`api-server/modelMethods/`](api-server/modelMethods/) | SQL-only resource stores, query/pagination helpers and transactional ledger commands |
| [`api-server/models/`](api-server/models/) | Domain/database models, write DTOs, validation rules and exact money types |
| [`api-server/app/gateways/`](api-server/app/gateways/) | External provider adapters |
| [`api-server/migrations/`](api-server/migrations/) | Authoritative embedded SQL migrations, checksums and runtime grant policy |
| [`client1/app/`](client1/app/) | Browser application state, transport, generated API DTOs, events and callback ownership |
| [`client1/service/`](client1/service/) | Browser booking cache and API-facing coordination |
| [`client1/views/`](client1/views/) | DOM views and shared form/dialog/action helpers |
| `client2/` | Vue 3 and TypeScript application in development and its separate design mockups |
| [`api-server/static/`](api-server/static/) | Browser bootstrap, styles, runtime configuration integration and packaged WASM assets |

The repository root is not a Go module. `api-server/` and `client1/` are separate
modules. Historical SQL under `db-server/sql/postgreSQL/` is not the authoritative
migration mechanism.

## 2. Go API and routing

Migration 0038 assigns stable keys to built-in security groups by their existing names. The menu display order and default account-review recipients use those keys. PostgreSQL protects keys and keyed groups, while memberships and capability grants continue to reference the group's numeric ID.

Migration 0039 protects against security administration lockout. Once an active account has all twelve any-scope CRUD grants for security groups, memberships, and grants, PostgreSQL checks affected changes at commit. A database-owned row serializes the checks. Fresh installations can create their first administrator before the protection activates.

The [Admin and SysAdmin grant export](docs/admin-sysadmin-grants.csv) captures the local configuration on 28 November 2026 for fresh-install review. The export contains 22 Admin grants and 155 SysAdmin grants. Booking Status appears under System Administrator and the captured Admin grants omit that resource.

The old grant script is limited to reproducing the historical 0039 snapshot. The current [permission matrix](docs/permission-policy.csv) is generated from [the Go registry](api-server/app/authorization/scope.go). Each row defines supported methods at one scope, fresh defaults for SysAdmin, Admin and User, and the required SysAdmin subset. Every protected route must match the registry in both directions. Run `go run ./cmd/contracts` from `api-server` after changing the registry. Release checks verify the matrix and [Client2 resource constants](client2/src/resources.ts) with `-check`.

Migration 0096 assigns immutable keys to registered resources, methods, scopes, and the verified and active account statuses. It resolves the old names once. An ambiguous or missing reference stops the upgrade. Later changes to the display name have no effect on authorisation. Unknown legacy entries keep their IDs and grants but cannot authorise a route. Session capabilities, grant validation and the last-administrator check use the keys. The existing account-state enum is still used in authentication, so preflight checks the two status mappings against it.

The built-in SysAdmin needs 20 grants with any scope. These cover management of security groups, grants and memberships, reads of the three security catalogues, user reads, creation and updates, security audit and system health. The transaction guard protects that minimum even during initial setup and retains an active SysAdmin once one exists. Scoped personal access, trip leadership and committee rules continue to apply. No group bypasses the normal capability checks.

For a new permission, update the registry and route tests, regenerate the contracts, and add a forward migration to assign any new keys and update the database's required-grant policy. Review additions for existing groups explicitly. Migration 0096 and later snapshots remain frozen once released. Application startup and `tm-migrate -check-runtime` verify the keys, protected policy and required grants without changing them. The operations API returns aggregate results under its existing any-scope GET permission.

Migration 0040 removes the built-in Admin and User groups' legacy Booking Status catalog grants on existing databases. Booking responses still include each booking's status, and the SysAdmin management grants remain in force.

The trip editor reads difficulty, status, type, and cost-group choices from `GET /trips/edit-lookups` under the `trips` read capability. The response exposes choice IDs and labels. Each configuration catalog retains its own management capability.

The Questionnaires administration page manages reusable definitions through the
any-scope `questionnaires` capability. Publishing appends an immutable definition
to `at_questionnaire_revisions`. Trips assign a specific published revision under
the existing trip write permission. Retiring a questionnaire removes it from
new assignment choices and keeps its current assignments and historical answers
available.

Migration 0042 copies legacy trip revisions and effective trip-type defaults into
the library. It preserves the legacy trip and revision lookup for archived JSON.
During backfill it preserves edit timestamps and restores the checkout write
guard. It identifies these triggers by function to support adopted databases.
New drafts pin the trip's assigned revision, including an empty assignment.
Existing drafts with one answered revision pin that version. Mixed existing
drafts keep each answer's original revision and require review and resubmission
where the participant revision differs from the booking's pinned revision.
Participant forms, validation, booking review, and checkout use the booking's
pinned definition. A change of trip archives the old answers and pins the
destination trip's assignment.

Migration 0041 retires Group Booking and removes the booking association and its
grants. Both migrations require a coordinated API and WASM cutover after a
database backup. Ordinary booking, participant, and financial records remain
linked through their existing keys.

Group membership administration lives under each account in Users. The browser
uses the existing versioned `/securityUserGroup` API and its `user_id` filter,
with group choices from `/securityGroup`. The fresh SysAdmin grants include
these reads and the Users read. Adopted installations should check equivalent
any-scope read access for custom membership administrators before rollout.

Inside Security Group, grant forms inherit the expanded group's ID and preserve
the existing `/securityGroupResource` contract. The finance views likewise bind
contextual forms to their payment or booking ID. Switching context reloads the
list at the first page and cancels the previous request. Standalone finance forms
provide a selector. Trip Cost Group lists use
`GET /tripCosts?trip_cost_group_id=<id>` to restrict the store query before
pagination. The unfiltered collection remains available to authorized callers.

The user editor loads account and membership status choices from dedicated `users` read routes. The status catalogs continue to have independent management grants.

WASM renders catalog, security and registration choices in case-insensitive label order after loading their lookup results. The booking trip picker sorts by name and departure date while keeping its original record indices for selection and nearest-trip defaults. PostgreSQL orders the user and booking participant searches by name, username and ID before applying the 25-result cap. Display ordering leaves the management lists and their pagination contracts intact.

`buildRouter` in `main.go` separates three boundaries:

1. **Public routes:** authentication entry points, selected registration lookups,
   content and Stripe webhook reception. Public registration is deliberate, not
   a fallback for endpoints with missing permissions.
2. **Session routes:** operations that require a valid session without the ordinary
   resource-capability check.
3. **Protected resource routes:** session authentication followed by capability
   approval, with record-level scope enforcement in the handler/service/store.

[`CapabilityRoute` and `AddRouteGroup`](api-server/localHandlers/helpers/routeGroups.go)
declare the permission resource alongside the path. Middleware reads the matched
route declaration; it does not infer permissions from URL segments. Nested routes,
aliases and custom commands must declare the intended canonical resource explicitly.
Route tests check the protected inventory and verify canonical resource names and
session requirements on representative nested, checkout, and alias routes.

The router also provides request tracing/deadlines, deliberate CORS configuration,
trusted-proxy handling, `/livez`, `/readyz`, `/client-config.js` and static serving.
The server implements timeouts, TLS and graceful shutdown. Integration availability
is a local configuration/initialization signal, not proof of successful provider use.

**Contract policy:** preserve existing paths, JSON fields and array response shapes
unless a contract change is intentional. Use explicit write/response DTOs; a database
model is not automatically a safe public response. Shared errors use
`{ "error": { "code": "...", "message": "..." } }`; legacy response compatibility
remains where required. Generated DTO/OpenAPI coverage is substantial but incomplete.

See [API contracts](docs/api-contracts.md) and [pagination](docs/api-pagination.md).

## 3. PostgreSQL and transactional integrity

- `sqlx` is the primary database-access approach. Stores use parameterized SQL,
  explicit projections and request contexts. The application configures a bounded
  connection pool and connection lifetime/idle limits.
- Stores contain persistence operations, not HTTP response writing. Services own
  multi-step validation and transactions; handlers translate errors to HTTP.
- Collections use bounded offset pagination and cursor navigation where supported.
  Cursor pages are navigation, not a transactionally consistent snapshot across requests.
- Use database constraints as a final integrity boundary, alongside application
  validation. Dynamic SQL identifiers/order clauses must be internally allowlisted.
- Migration owners and runtime roles are separate. Runtime grants are explicit;
  creating a new table does not automatically grant runtime access. Restricted audit
  and queue permissions must remain restricted.
- `schema_migrations` records migration names/checksums. Startup/readiness check schema
  compatibility; startup does not silently apply migrations. Never edit applied
  migrations or historical dumps to implement a schema change.
- Migration 0033 adds `compatible_since` to the ledger without changing application data.
  The migration runner records an explicit compatibility floor for a tested expansion
  in the same transaction as the schema change. API readiness requires every embedded
  migration and checks its checksum. An API built with this policy may also accept newer
  ledger entries when each entry declares a floor the binary supports. The migration
  runner still rejects unknown entries. Pre-0033 binaries require a coordinated cutover.

Migration 0036 checks for capitalization conflicts and adds a unique index on
`lower(username)`. Username login uses the same comparison, while account
records retain their display capitalization. Apply the migration with an API
cutover. Existing duplicates must be resolved before the migration can run.

**Concurrency:** account/profile writes carry database versions from migration 0025.
Migration 0029 extends this to trips, trip prices and trip price groups.
Migration 0032 adds voucher and group booking versions with a default of 1 for
existing rows. An update trigger advances each version. The migration also
handles audited schema adoption when the columns already exist. Protected PUTs
require the version returned by the latest read and respond with
`409 stale_record` for missing or stale versions. The editors preserve unsaved
input and offer a confirmed reload. Apply 0032 before starting the matching API.
Migration 0034 applies the same mechanism to security group definitions, grants,
and memberships. The browser sends the version captured with the record, and
the update predicate protects the write and its audit transaction. Explicit
response DTOs and generated API and WASM contracts preserve the existing JSON
fields and include the version. Existing records start at version 1.

**Identity:** migrations 0026/0027 enforce normalized nonblank member-code uniqueness
and allocate codes on insertion, preserving all ID digits. Existing duplicate codes
require owner reconciliation; migrations do not silently rewrite member identities.

**Financial invariants:** checkout preparation/finalization, payments, refunds and
derived booking status stay in [`paymentLedger`](api-server/modelMethods/paymentLedger/)
and the corresponding services. Preserve immutable quotes, provider references,
audit/event history, ownership and trip-before-booking lock order. Provider callbacks
and recovery are retry-safe/idempotent; provider results and webhook signatures are
validated. External calls must not run while holding business database locks.
Use exact decimals or integer minor units at provider boundaries. Voucher fixed-price
writes now remain exact from JSON decoding through PostgreSQL persistence; legacy
read DTOs retain compatibility representations.

See [runtime database permissions](docs/runtime-database-permissions.md),
[payment operations](docs/payment-operations.md), [notifications](docs/booking-notifications.md)
and [operational monitoring](docs/operations-monitoring.md).

### Shared Cost Groups and Fee Rates

Use a shared Cost Group lookup and a typed Fee Rate table for trip fees, membership dues, and equipment hire. A Cost Group belongs to a fee type and identifies a rate schedule. Multiple trips, membership offerings, or hire items can share a group of the appropriate type. Enforce that type when assigning a group.

Each fee rate belongs to a Cost Group and records its amount, currency, charging unit, and applicable pricing choices. Use enum values or foreign keys to lookup records for all choice fields. For inapplicable choices, store a defined `N/A` enum value or the ID of a reserved `N/A` lookup record. Keep those records protected and exclude them from unrelated selectors. The fee editor fills in `N/A` based on fee type, and PostgreSQL enforces which fields require `N/A` or an applicable choice. A fallback such as `Any season`, if introduced, has its own value and explicit matching priority.

| Fee type | Example Cost Group | Member status | Age group | Season | Charging unit |
|---|---|---|---|---|---|
| Trip | Standard weekend | Member | Adult | Summer | Per participant |
| Membership | Annual membership | N/A | Adult | N/A | Per term |
| Equipment hire | Standard tent hire | Member | N/A | N/A | Per item per day |

Enforce unique pricing combinations within a group. If rates have effective periods, prevent overlapping periods for the same combination. One Fees screen can manage the shared register and show the choices relevant to each type. Keep trip eligibility, membership renewal, and hire availability and billable duration in their respective workflows. Each workflow can produce a common charge line. Preserve the description, quantity, unit price, and currency on confirmed charges.

Migration 0085 implements the shared register in `at_cost_groups` and `at_fee_rates`. The examples above illustrate possible pricing dimensions. Original trip rates retain the existing participant-day calculation. For trip and hire products, age and membership determine variant eligibility separately. Membership fees depend on age and visibility. Joining and renewing use the same rates. Inapplicable direct lookup fields have an explicit `not_applicable` choice. New trips reserve products and use their fees. Direct hire uses the same products and pools. Membership terms use the same fee register without consuming stock.

Migration 0086 centralizes dated eligibility and identifies the installation's member status by a protected foreign key. Migration 0087 standardizes names for moved objects. See [Phase 2 storage and verification](docs/client2/DATABASE.md#phase-2) for retained objects, migration ordering and rollback.

## 4. Authentication and group-based permissions

Active authentication methods are email OTP, bcrypt password verification followed
by email OTP, and Google OAuth. They converge on database-backed session cookies.
SRP/WebAuthn references in old notes are not evidence of an active implementation.

[`services/authentication`](api-server/app/services/authentication/) and
[`modelMethods/authentication`](api-server/modelMethods/authentication/) now cover
principal/account reads, identity linking, token issuance, registration, OTP login,
OAuth enrollment and email verification. Registration proof consumption and account
creation are one transaction. OTP proof consumption, account checks and session
creation are one transaction. Failed writes roll back proof consumption; successful
proofs cannot be replayed. Passwords are hashed before pending-registration persistence;
bearer tokens are stored as digests. Preserve secure, HTTP-only, same-site cookies.
The session cookie is host-only. Browsers keep cookies for localhost and a LAN
IP separate, even when both addresses connect to the same API. The shared session
cookie helper also expires a matching legacy domain cookie during sign-in,
logout, or verified email change. OAuth callback and continuation cookies follow
the configured OAuth host.

OAuth callback state is bound to the initiating browser, uses PKCE and is separate
from registration continuation. Verified provider identity is required for linking.
The browser submits signup data without logging the registration payload.
Email signup stages the selected account privacy preference with the hashed
profile. Verification copies it into the existing account column. The shared
checkbox describes trip report redaction and booking name search visibility.
Email signup uses a details form followed by a code form. Resend stages the
same submitted details through the registration endpoint. Changing the
email returns to the details form, and verification checks the current email
when the client supplies it. Successful verification enters the approval state.
Both signup forms use a retryable age-group lookup and explain the approval
requirement. New Google accounts enter the verified state pending administrator
activation. The Google popup reports approval separately from sign-in. The
parent checks the session before switching to signed-in mode. An expired
continuation returns a restart action to the popup.

The user administration list offers a confirmed approval email action for active
accounts. The server checks the users POST grant and any scope, selects the
recipient from the account, and queues one standard email per account. The
notification worker handles delivery and retries.

Client2 email and Google signup require a calendar birth date from 1 January
1900 through today in Pacific/Auckland. Both signup paths and account edits
ignore any age group sent by an older client. Pending verification records
created with the old field remain usable. Account reads derive the current
age group ID from the non-overlapping ranges in `et_user_age_groups.age`.
Zero means no matching range or no date. A gap in the ranges does not
prevent registration or profile edits. Client2 previews the current group
from the same ranges while editing, with no effect on price or eligibility.

TM2 evaluates age at local trip departure, the first hire day or the start
of the quoted membership cover. Each birthday belongs to the older range.
Categories without an age range, such as Life, cannot be inferred from DOB.
Original unpriced booking calculations also use the trip start. Original
bookings with a recorded price retain their existing rate lookup where one
was assigned. The legacy `st_users.user_age_group_id` column also covers
original accounts without a usable birth date. No new assignment is written.
Keep the column until these remaining historical dependencies are retired.

WASM views use the transport's typed API error unwrapping for recovery and
validation feedback, which supports the Go and TinyGo clients.
Password sign-in shows the credentials form first and replaces it with the
code step after the server accepts delivery. The code step offers resend and
a return to sign-in. Password recovery opens a separate screen. Google popup
messages and popup-close events initiate an asynchronous session lookup.
Linking changes only identity fields and checks current account state. Enrollment
updates only permitted profile fields with concurrency checks; it must not overwrite
passwords or administrative activation decisions.

Password reset and logout use the authentication service and store. Reset still
consumes the proof, changes the password and invalidates sessions transactionally.
Login account lookup and legacy login-token issuance use the same service. The
registration proof and hashed profile are inserted together, and failed delivery
discards the pending proof.
OTP delivery cleanup also uses the authentication service and scopes deletion to
the issued proof and its account. OAuth session issuance uses the same token store.

Permissions are grants through user groups for a resource, HTTP method and scope.
The protected middleware reads grants through the
[authentication store](api-server/modelMethods/authentication/capability.go).
[`SupportsScope`](api-server/app/authorization/scope.go) rejects unsupported ownership
semantics. Middleware approval does not establish ownership of a particular record;
enforce access on collections, individual/nested records, mutations and referenced parents.
Role names displayed by the UI are not the authorization mechanism.

**Owner-approved Trip List policy:** standard users may see all trips and participant
names, respecting hidden profiles. Migration 0028 grants the standard User group
`GET tripsReport any` and removes its unsupported `own` report grant. This does not
grant other users' booking mutations, broader account reads or finance administration.

## 5. WASM frontend and UI conventions

The WASM shell announces operation results through a visually hidden ARIA live
region. Item editing and loading states stay in their owning views. The browser
smoke checks verify that the shell has no message history box and that profile
and booking updates reach the live region.

Administrator and System Administrator screens share administration styles in
`tm-components.css`. The main view owns Close page and returns to the preceding
application route, falling back to Home. Visible edited forms require confirmation
before closing. Payment and refund lists use labelled summaries, and gateway
credential status is grouped by provider.
Administration screens use a centered content width, responsive field columns,
and separate record summaries and action groups. The browser smoke test checks
alignment and overflow using rendered geometry.
The shared `RowEditor` moves a view's single edit container beneath the selected
record and returns it to its original location for Add. Moving the container
keeps validation, capability checks, stale-record recovery, and lookup retries
with the active edit. Browser coverage checks inline placement and focus.
Top-level rows use a triangle and clickable summary when expansion reveals
related records. Security Group opens resource grants, Users opens memberships,
and the member Trip List opens its trip roster. Trips and Trip Cost Group load
bookings and costs when opened and cancel the child load when collapsed.
My Bookings groups participant access with the booking details. System catalogs
use plain rows with separate Edit and Delete actions. Finance, Questionnaires,
and Booking Vouchers show their own record details directly in the list.
Finance edits retain the original booking or payment association, and the
ledger rejects reassignment in the same transaction.

Administrative record selectors restore IDs after populating their options. A missing required choice leaves the form invalid, an unset optional choice displays **Not set**, and an unavailable saved choice requires operator action before submission. Zero remains a valid ID for account and member statuses. The user lookup reapplies selection after search results replace its options. Payment and refund forms load their choices asynchronously before rendering and cancel obsolete loads. They preserve known booking or payment references, including current references outside the lookup results. My Bookings retains its deliberate new-draft trip preselection and restores the trip for existing drafts.

The client uses Go/TinyGo plus `syscall/js`, not a separate SPA framework. Runtime
`/client-config.js` supplies the API prefix; requests use the current origin rather
than a compiled localhost address. WASM browser code belongs in `client1/`; do not hand-edit
generated WASM or the compiler-supplied `wasm_exec.js`.

Both Docker build paths pass `-no-debug` to TinyGo. The API image packages
`main.wasm` alongside its compiler-supplied runtime and generates
`main.wasm.gz` from the selected artifact during the image build. The browser
uses the existing `/main.wasm` URL. The static handler serves gzip when the
request accepts it and uses the original WASM as the identity fallback. Both
representations use `application/wasm`, vary by `Accept-Encoding`, and use
separate content-based ETags for cache revalidation.

- Use the existing transport/API adapters and generated contracts. The generated
  `finance_generated.go` and `finance.openapi.json` names are historical: they also
  cover booking, trip, pricing, account and security contracts.
- `LoadScope` owns a view's request generation and context. Cancel loads on hide/reset,
  and reject obsolete results before changing records, cursors or DOM. Cancellation
  cannot undo a server-side commit; reload authoritative state before retrying an
  uncertain mutation.
- `domEvents` owns callbacks/listeners and releases removed subtrees. Dialogs are
  view-owned, cancellable and restore focus. Avoid new unmanaged `js.Func` callbacks.
- Inline account forms capture their own record/fields and use account-specific IDs.
  Never let one form submit another form's current-record state.
- Inline membership forms capture their own record version and select element,
  have unique control IDs and focus the select on open. Security editors offer
  confirmed reload for concurrent changes.
- Shared helpers provide validation feedback, busy states, empty states and confirmation
  dialogs. Conflicts preserve edits and offer confirmed discard/reload; cancellation
  preserves the form. Operation results are announced through a persistent
  status region even when message history is collapsed.
- Member account forms opt into the shared member form styles in
  `tm-components.css`. My Profile uses the responsive booking field grid,
  while sign-in, registration, recovery, and code verification use stacked
  controls. Google registration completion uses the same surfaces and inputs.
- `Action`/`ActionFor` declare permission method/resource metadata at construction.
  Visibility must not depend on button text. The server remains authoritative.
- Native buttons, expanded/controls attributes, focus styles, wrapping layouts and
  viewport settings support keyboard/mobile access. Continue applying these patterns
  when touching older views; existing checks are not a complete accessibility audit.
- Trip List pages trip summaries, fetches bounded participant pages on expansion,
  and cancels pending detail loads when the view is left. Its booking action
  stays disabled during a summary refresh. The legacy full report API remains
  compatible.
- The member Trip List requests the `tripsReport` schedule view, which filters by
  month overlap, type, and grade before paging by start date and ID. Its filter
  values can be shared in the page URL. The filter options use the same report
  capability as the schedule. Schedule summaries include display metadata and
  descriptions, while participant records continue to load on expansion.
- The bootstrap loads the base theme before the component styles. The schedule
  filter panel and sign-in card use the shared surface, border, and radius
  settings, and both inherit the base font.
- My Bookings uses the shared card styling for trip names, dates, status,
  participant count and total. Secondary actions and participant access sit
  inside each booking's disclosure. The guided booking steps retain the trip
  summary and share a responsive layout with the grouped participant form.
- Migration 0035 adds participant snapshots and `trip_answers` to
  `at_booking_people`. Trip types provide default questions and organizers can
  publish trip-specific revisions. Participant saves lock the trip and booking,
  check the questionnaire revision, and write the details in the same transaction.
  Revised answers retain a copy of the previous revision's responses. The booking
  people endpoint serves details within existing booking scope. A separate
  report endpoint checks that the requester owns the trip before returning details.
  Editable drafts support changing the trip or replacing a participant. Trip
  changes keep the roster, archive answers with their trip and revision, and
  clear the active answers. Participant replacements require fresh details and
  discard the prior person's answers from the replacement record.
- New bookings require complete participant fields and required trip answers
  during review, new checkout preparation, and free confirmation. Existing
  bookings and already-open checkout attempts retain their original path.
  Submitted membership categories are stored independently of the verified
  account membership used in pricing. Build and verify the new image before
  applying migration 0035 and its runtime grants, and coordinate the API cutover.
- Trip edit forms load difficulty, status, type, and cost-group options before
  rendering. The view cancels the lookup on hide or reset and offers Retry on failure.
- Make Booking's Add Person form uses
  [`userView.NewPersonAutocomplete`](client1/views/userView/personAutocomplete.go)
  for one visible input with suggestions below it.
  [`bookingPeopleView`](client1/views/bookingPeopleView/bookingPeopleView.go)
  supplies `GET /bookings/{id}/bookingPeople/lookup` and validates the separately
  stored person ID before saving. The endpoint searches display names and returns
  up to 25 matches, subject to booking access and person visibility. The picker
  fills the selected account's full name, membership category, and read-only
  member number. It searches after two characters and a 250 ms pause. It uses `domEvents.Timeout`
  for the delay and `LoadScope` with `RequestContext` to cancel superseded requests
  and discard late responses. Users can select by keyboard or pointer. Editing
  the text clears the ID. Existing participants keep their saved form details,
  and an ID lookup supplies the current membership number.
- Test compiler-sensitive code in both builds. A real TinyGo startup failure was caught
  during the conflict changes. The current code uses typed error unwrapping and direct
  JSON destination pointers instead of introducing unsupported reflection paths.

See [browser lifecycle](docs/frontend-lifecycle.md) and
[the implementation/verification record](docs/authentication-ui-release-follow-up.md).

### My Bookings form and draft actions

My Bookings shares the Trip List period, month, trip type, and grade controls.
It defaults to Past trips and saves its selections separately in the URL under
the `booking_` prefix. The `/myBookings` schedule view applies the shared trip date
and classification predicates to the member's own bookings before pagination.
Filter options use the My Bookings read capability. New filter selections reset
pagination, and leaving the view cancels pending list requests.

My Bookings loads Trip choices when the booking form opens. The bounded
`GET /myBookings/trips` route uses the `myBookings` read capability and returns
trip IDs, names, and dates for trips with both dates set. New, Edit, and Back to booking details share the
lookup. Saved drafts open on their current trip. The form shows loading,
an empty result, or an in-view retry. Leaving or resetting the view cancels the lookup. The booking
list uses the booking status,
checkout session, and payment history to hide draft actions for locked bookings.
Cancel draft confirms before using the booking delete endpoint. Back to My
Bookings returns to the list from each guided step, preserves saved work, and
confirms before discarding form edits. A hosted checkout cancellation returns
to the list and refreshes booking status. Review reports unavailable pricing
separately from missing participant details. Participants remain visible in
read-only mode. The API enforces booking and
participant write restrictions, including when a full refund leaves a zero balance.

## Client2 web application

**Replacement decision, 30 December 2026. Development in progress.** Client2
will replace Client1. Develop the UI and required Go API changes together on
`codex/client2`. Preserve the Client1 and API baseline on
`codex/project-improvements`. Keep the existing build as a reference during
development. Current Docker packaging and release checks still target Client1.

The [first working Client2 build](client2/README.md) uses Vite and Vue Router
history under `/client2/`. The Go server serves the shell and hashed assets from
`./client2-dist` separately from the existing static handler. A development
Compose overlay can mount this build read-only. The application uses the
existing identity, grants and TM2 endpoints. The root URL remains unchanged
until the replacement is ready.

Ship the replacement UI and matching server as one tested release. Every
supported task must work without the old UI or WASM. Preserve existing data,
permissions and payment history across cutover. See the [replacement plan](docs/client2/ROADMAP.md)
for release checks and the [feature register](docs/client2/FEATURES.md) for
proposed scope, current Client1 coverage and API questions.

| Responsibility | Agreed choice |
|---|---|
| Browser application | Vue 3 single-page application with TypeScript |
| Development and build | Vite, producing static HTML, JavaScript, CSS and assets without a Node.js production runtime |
| Design and layout | Vuetify Material Design components, Layout and Grid, shared component defaults, utilities and CSS variables |
| Icons | Google's official [Material Icons](https://developers.google.com/fonts/docs/material_icons), self-hosted |
| Navigation | Vue Router |
| Shared application state | Pinia for session presentation, capabilities and UI preferences |
| Server data | TanStack Vue Query for fetching, caching and invalidation |

Use one set of responsive layouts and component defaults so screens share
spacing, typography, navigation behaviour and form controls. Map the existing
published Appearance settings to the Vuetify theme and preserve usable defaults
when branding is unavailable. See the [design reference](docs/client2/DESIGN.md)
for proposed components, layout and interaction checks.

**Session and permissions.** Serve Client2 on the same HTTPS origin as the API to
reuse the host-only, HTTP-only session cookie. Use the API prefix supplied by
`/client-config.js`. Relative to that prefix, `GET /auth/status` reports sign-in
state, `GET /auth/menuUser/` provides menu identity and `GET /auth/menuList/`
returns the signed-in user's capabilities. Use `POST /auth/logout/` to end the
session. Clear user-specific state and cached responses when the session ends
or the account changes.

Preserve email OTP, password plus OTP and Google OAuth. Use resource, method
and scope to present navigation and actions. The API remains responsible for
ownership, authorization and business rules. Discuss any proposed change to
authentication, permissions or API contracts with the owner before implementation.

**Licensing.** Require open-source software and assets with no mandatory licence
fees or subscriptions. Vue, Vite, Vuetify, Vue Router, Pinia and TanStack Query
use MIT licences. TypeScript and Google Material Icons use Apache 2.0. Review
the actual versions and transitive dependencies when selected and on upgrades.
Bundle fonts and icons locally and retain required copyright, licence and
attribution notices. Discuss exceptions or costs with the owner in advance.

## 6. Docker, runtime configuration and release operations

Default [`Dockerfile.apibuild`](Dockerfile.apibuild)/Compose builds compile the frontend
from source and package the matching WASM/runtime pair. [`Dockerfile.client1`](Dockerfile.client1)
also supports separate artifacts. Compiler-stage parity is checked to prevent drift.
Keep toolchain versions/digests aligned; do not upgrade them incidentally.

| Setting / entry point | Meaning |
|---|---|
| `CLIENT_BUILDER` | Docker build argument selecting `go-builder` or `tinygo-builder` |
| `TM_CLIENT_BUILDER` | Compose input for the self-contained frontend build |
| `CLIENT_IMAGE` | Explicit prebuilt artifact override; omit it for the self-contained default |
| `api-server/.env` | API runtime and Compose interpolation file for all profiles, including development mode, email redirection and Stripe test mode |
| `TM_API_DATA_SOURCE` | Explicit Compose override for runtime `DATA_SOURCE`; otherwise Compose supplies `DB_*` |
| `TM_DB_SSLMODE` | Compose sets DB_SSLMODE for the DB_* fallback. The local default is disable. Set verify-full and configure a trusted CA for remote PostgreSQL. |
| `TRUSTED_PROXY_CIDRS` | Deliberate trust boundary for forwarding headers |
| `DEV_MODE` / `EMAIL_DEV_MODE_ADDR` | Development mode routes all application email to one required inbox; Compose reads both from `api-server/.env` |
| `STRIPE_TEST_MODE` | Requires configured test credentials and rejects live provider responses/events; it does not convert live keys |

Development mode requires exactly one valid inbox at startup. The shared
mailer and the Gmail gateway enforce that destination for authentication,
password resets and notification delivery, including after Gmail reconnection.
New Stripe Checkout sessions also use the development inbox as the customer
email. With development mode disabled, the API uses registered recipients and
requires the development inbox setting to be empty. Production deployment
validation also requires explicit false values for both development and Stripe
test mode. Never read out or commit real env files, credentials or tokens for documentation.

The final API image runs as UID 10001 with read-only filesystem, temporary `/tmp`,
dropped capabilities and runtime-mounted credentials. PostgreSQL 17 uses its own data
volume; the older volume is retained for an explicitly managed rollback, not attached
to a newer server. Database/Adminer/debug ports are locally restricted; Adminer requires
the tools profile. Select final, interactive and debug targets deliberately.

`scripts/build-application.ps1` builds both components, records the source revision,
marks dirty builds and optionally requires a clean tree. It starts no containers and
applies no migrations. Default `docker compose --env-file api-server/.env --profile prod up --build -d` now builds
both components unless an explicit prebuilt override is supplied. Recreating a container
alone does not rebuild artifacts. Use BuildKit; routine cache pruning is not required.

Published builds default to building the client from source. When supplied a
prebuilt client digest, the release builder checks its compiler and source
revision labels. The deployment script checks the API image digest and revision,
checks the schema and effective database grants with the candidate image and target
runtime account, waits up to 120 seconds for API health, and leaves database
dependencies running. `-Preflight` runs these identity, configuration and database
checks without replacing the API.

Immutable production image approval, monitoring and recovery are separate operator
actions: see [release operations](docs/release-operations.md),
[PostgreSQL upgrade](docs/postgres-upgrade.md) and [test-mode controls](docs/test-mode.md).

## Shared browser theme

The WASM shell, standalone content pages, and Trip Manager checkout return pages load the same base and component stylesheets. Shared CSS variables define branded controls, selection, overlays and report status colors.

Migration 0037 adds an append-only appearance revision table and grants appearance editing to groups with the security-grant update capability at any scope. The migration matches capability names case-insensitively to support adopted databases. Public styles and branding are served before WASM loads, with built-in defaults available when the store cannot be read. Coordinate the migration and API cutover because no compatibility floor is declared.

System Administrator → Appearance previews branding locally and publishes validated settings through the `siteAppearance` capability. Publication records the actor and time and checks the version atomically. Restore defaults and restore previous publish new revisions, preserving the history. The browser reloads after successful publication.

The disposable release smoke workflow checks appearance permissions, contrast validation, stale edits, image uploads, publish and restore, and how the published stylesheet is applied on standalone, checkout return, and in-app routes.

## 7. Accepted decisions and reasons

| ID | Decision | Reason / consequence |
|---|---|---|
| TM-01 | Keep the layered monolith; migrate incrementally | Preserve tested contracts and focus changes; no general rewrite is approved |
| TM-02 | Declare route capabilities explicitly | URL layout, nested paths and API prefix must not determine authorization |
| TM-03 | Enforce ownership separately from capability approval | An allowed method does not authorize another user's records or parent references |
| TM-04 | Keep financial writes in ledger commands/services | Preserve atomic state, provider idempotency, recovery and audit history |
| TM-05 | Couple one-time proofs with their database action transaction | A transient failure must not strand an otherwise valid registration/login |
| TM-06 | Use narrow OAuth/account commands and explicit DTOs | Prevent accidental credential disclosure or overwriting concurrent account decisions |
| TM-07 | Separate migration owner and explicit runtime grants | Runtime credentials must not become schema owners or gain automatic future access |
| TM-08 | Return versions on protected full-edit workflows | Row locks alone cannot detect a stale browser form |
| TM-09 | Preserve Go and TinyGo, with matching runtime assets | Host compilation or one compiler's success does not prove browser compatibility |
| TM-10 | Build frontend and API together by default | Prevent the stale-WASM packaging failure seen with the earlier Compose workflow |
| TM-11 | Standard members can read the global redacted roster | Explicit owner decision; retain hidden-profile protections and booking ownership |
| TM-12 | Keep test delivery/payment flags explicit | Testing must not accidentally contact real recipients or accept live payment activity |
| TM-13 | Declare backward-compatible expansions explicitly | Enable verified application rollback across compatible migrations while preserving required checksum checks and coordinated cutovers for other changes |
| TM-14 | Replace Client1 with [Client2](#client2-web-application) using Vue and Vuetify | Ship the required Go API changes with the new UI. Retain the session and capability model. TM-09 and TM-10 continue to govern the historical Client1 build. |
| TM-15 | Use open-source client2 dependencies and assets without required licence fees | Keep the UI deployable without a subscription and review licences as dependencies change. |

## 8. Completed changes versus remaining limitations

The dated [first follow-up](docs/architecture-ui-follow-up.md) and
[subsequent follow-up](docs/authentication-ui-release-follow-up.md) preserve details
and verification evidence. Their deployment observations are historical.

| Completed area | Result |
|---|---|
| Resource boundaries | Stores/services for catalogs, group bookings, participants, vouchers and other core resources; Trip Type create-table regression fixed |
| Account safety | Address limits aligned; shared error DTOs; account/profile versions; unique member codes; isolated inline forms |
| Authentication | Core service/store including capability lookup, route inventory and alias checks, narrow OAuth changes, atomic registration/login and request-context propagation |
| Money/concurrency | Exact voucher writes, trip and pricing versions in 0029, and voucher and group booking versions in 0032 |
| UI | Capability actions, conflict recovery, keyboard controls, cancellable rosters, status announcements, and reliable trip edit lookups |
| Build/verification | Self-contained frontend/API build, compiler parity and artifact identity checks, deployment health wait, and expanded browser checks |

Checkout status uses the checkout service to resolve the owned booking's Stripe
session through the payment ledger and query Stripe through the gateway. Status
checks are read-only. Google OAuth uses the authentication service and store for
state, registration proofs, and session lookup, with provider exchange and
identity retrieval in the gateway. HTTP handlers set cookies and redirects.
Authentication rate limiting keeps request policy in middleware and records
attempts atomically through the PostgreSQL authentication store.

The Stripe webhook handler verifies the signed event and passes the checkout
session to the checkout service. The service checks payment eligibility,
attaches the session when recovery is needed, and finalizes through the
transactional ledger. Redelivery can safely retry finalization.

The Gmail credentials service serializes reconnect, refresh, and credential
replacement. It owns session-bound renewal state and saves a usable token
before activating the new gateway. The Gmail gateway makes provider exchanges.
The handler enforces the credential grant through the authentication store.

The appearance service owns publication, defaults, and restoration through
the appearance revision store. The authentication service owns Google account
selection and continuation, registration age-group checks, and login,
registration, and password-reset email workflows. Simple resource handlers
can call dedicated stores directly. The `dbAuthTemplate` package has been retired.
Authentication service and store tests cover token hashing, purpose and expiry,
concurrent consumption, cancellation, password preservation, and session revocation.

Route IDs and request sessions use the shared HTTP helpers. Protected checkout
handlers use the standard unauthorized response when a required session is
missing. The checkout success page can render without a session, including in
test mode. The unused generic CRUD and pagination code in
`dbStandardTemplate` has been removed.

**Remaining limitations / follow-up candidates, not claims of completed work:**

| Priority | Area | Guidance |
|---|---|---|
| Medium | Partial concurrency coverage | Catalogs and other resources still have unversioned edits. Extend deliberately where concurrent full edits pose a material risk; update callers and tests together |
| Medium | Contract and validation coverage | Some legacy resources still reuse models or handwritten contracts. Extend explicit DTOs and resource-specific validation as features change; the generator is not complete domain validation |
| Medium | UI duplication and accessibility | Continue shared components, unique control IDs and lifecycle ownership. Manual screen-reader, device and broader visual audits remain necessary |
| Operational | Environment and provider acceptance | Recheck actual migrations, roles, monitoring installation and required integrations. Automated provider fakes do not establish real Gmail/Google/Stripe readiness |
| Low / conditional | Build/configuration maintenance | Record approved artifact digests, keep compiler stages aligned, and verify database TLS settings and trust roots for remote deployments |

No additional wholesale checkout migration is required by this checkpoint. Its
service/ledger boundary is the pattern to preserve, not unfinished generic CRUD work.

## 9. Verification and deployment handoff

The [fresh install procedure](docs/fresh-install.md) describes schema setup, runtime-role verification, and first SysAdmin bootstrap. Bootstrap uses an already verified account and the built-in group key.

The consolidated fresh-install snapshot covers migrations 0001 through 0039 and the initial grant policy. `tm-migrate -fresh-baseline` requires an empty schema and records the covered migration checksums in one transaction. Existing databases keep their recorded history and apply pending migrations through the standard command.

Relevant commands from the repository root:

```powershell
./scripts/verify-release.ps1
./scripts/audit-dependencies.ps1
./scripts/verify-postgres-upgrade.ps1
```

Release verification checks generated contracts/configuration policies, both frontend
builds, Deno-hosted WASM package tests, API/PostgreSQL tests and vet, packaged runtime/Chromium,
health and graceful shutdown. Dependency audit and upgrade rehearsal are additional
checks, also wired into CI. CI covers pull requests and pushes to `main` and
`codex/project-improvements`; do not infer a remote run passed from a local result.

On 23 November 2026, full release verification passed locally for `23bcf5e`.
The exact Go-built rollout image also passed Chromium smoke verification.
Checks covered session and ownership rules, account forms and conflicts, trip
edit and booking flows, status announcements, keyboard navigation, and mobile overflow.

The [Chromium booking smoke test](scripts/release-smoke.mjs) exercises Add Person
by typing a name, selecting a match with the keyboard, editing the text to clear
the selection, and selecting again before saving the participant.
The same test uses a longer deadline for browser navigation, waits through
transient context replacement during a reload, and reports unexpected browser
protocol errors with their messages.
The runtime verifier gives its disposable database a bounded startup period
and reports database startup logs if readiness fails.

The same revision was deployed to the local Compose stack after a database
backup and grant check. Migration 0032 was recorded, the API passed readiness,
and the operations check reported zero alerts. External alert delivery,
live provider integrations, and manual screen-reader and device checks remain
unverified at this checkpoint.

For an **authorized local rollout**, prepare runtime settings/backup and verify
migration/grant state first. The local helper prompts for the migration owner's
password, applies pending migrations and refreshes runtime grants:

```powershell
./scripts/build-application.ps1 -RequireClean
./scripts/migrate-local.ps1
docker compose --env-file api-server/.env --profile prod up -d --no-deps --no-build --force-recreate --wait --wait-timeout 120 apiserver
docker compose --env-file api-server/.env --profile prod exec apiserver /app/tm-operations-check
```

These commands are guidance, not actions performed by reading/updating this guide.
Pre-0033 APIs check the exact migration ledger and reject newly applied migrations.
Coordinate the 0033 and 0034 migrations and API replacement to limit downtime. Use the production
release procedure for production. Recheck schema compatibility
before rollback; do not restore old financial data to simplify an application rollback.

## 10. Removed booking experiment

The original booking, pricing, and payment workflows are the application baseline. The parallel trial implementation and its executable migrations were removed. Fresh installations use the original schema through migration 0042 and skip the retired migration numbers 0043 through 0061. Existing databases may contain those ledger entries and the trial's stored records. The migration runner and readiness check accept each retired entry only when its original checksum matches. This code removal does not alter stored data.

Verification on 4 December 2026 covered the API and PostgreSQL tests, Go vet, the Go and TinyGo client builds, WASM package tests, and packaged Chromium checks. A disposable database created by the previous release also passed the cleaned migration runner and runtime checks while preserving the retired schema and its ledger entries.

## 11. TM2 schema foundation

### Current Client2 storage

From 0083, all application objects live in the configured schema, normally
`public`. Earlier migration descriptions below record how the models were
introduced. New development uses `at_tm2_*`, original operations retain
their existing tables and only upgraded installations with a retired
experiment have `trial_*`. The API uses the configured schema even in
isolated tests. Resource names, routes and provider metadata keep their
existing TM2 identifiers.

Migration 0083 moves tables, dependencies and functions in one transaction.
0084 binds the questionnaire insert to an explicit table alias. Apply through 0096
before starting the matching API. Keep the two financial ledgers, pinned
questionnaires, ownership and identifiers separate. Only signed-in users
with the original read capabilities see the corresponding **Previous records**
lists. Migration 0088 captures a restricted reconciliation register and
exposes read-only history through two invoker views. Client2 includes these
records in My bookings and Manage trips without creating live events,
inventory or ledger entries. See [historical conversion](docs/client2/DATABASE.md#phase-3).
The retired experiment is outside application access.

Migration 0089 grants SysAdmin any-scope GET for securityAudit and operations.
Client2 presents a redacted, paginated audit and sends the displayed version
on group, grant and membership removal. See [Phase 4](docs/client2/DATABASE.md#phase-4)
and [API contracts](docs/api-contracts.md#security-administration).

[Phase 5](docs/client2/DATABASE.md#phase-5) adds an account and cycle approval before
each new purchase, including renewal, free terms and manual deposits. A decision
stores its reviewer, date and applicant-visible message. A decline permits a new
application. Approval does not reserve a price or activate membership. Checkout
rechecks the offer under the account lock. The membership summary uses
`is_member_on` for today and for the event-local trip date. Separate member and
administration endpoints and grants are listed in the [membership contracts](docs/api-contracts.md#club-membership).
The same-checkout flag is reserved for combined payment and defaults off.

Phase 6 separates advertising from opening bookings. Migration 0091 permits
a planning group to stand in for a named leader on drafts. Advertising needs
dates, location and trip type. To open bookings, an administrator must assign
an eligible named leader. A planning group has no questionnaire privileges.
The `plan_event` routine serializes edits, checks versions and revalidates
reservations. Series and CSV rows use the same checks as individual trips.
Once bookings exist, 0092 allows only the assigned leader to revise operational
details and notify the group directly. Replies are private to each recipient
and the leader can follow up on withdrawal requests. The [trip planning
contracts](docs/api-contracts.md#trip-planning) describe the access checks.

Migration 0093 stores a shared, versioned booking policy. Client2 calculates
deadlines in the trip time zone and saves the resulting dates per draft.
A null opening becomes the actual publication time in the publication transaction.
Migration 0094 resolves membership fees by age for joining and renewal, counting
each matching variant once even if both historical eligibility flags exist.
Trip pricing continues to check dated membership.

Migration 0095 adds a late cancellation percentage to the versioned policy.
Each trip stores its own rate in basis points. A new draft inherits the
club rate when the caller omits it. An edit that omits the rate retains the
saved value. Explicit zero waives the pre-departure penalty. The full fee
and committee exception rules from departure remain in force.

See the [cutover and reconciliation guide](docs/client2/DATABASE.md) for
upgrade checks, naming and rollback.

### Migration history

Migrations 0062 and 0063 introduce the parallel TM2 schema. The `public`
application schema uses `tm2`. Other application schemas use `tm2_` followed by
the MD5 of the application schema name so disposable installations can coexist.
TM2 references shared accounts and security groups, with age bounds stored in
`et_user_age_groups.age`. Migration 0064 fills unset, uniquely named standard
bands using the original signup cutoffs, assigning each boundary
birthday to the older band. It skips defaults that conflict with configured
ranges. Custom categories such as Life are left unset. TM2 has its own events
and never links them to legacy trips.

The existing Age Groups editor can set or clear a whole-year range. It uses the
existing catalogue write capability and any scope. Omitting the range from an
older client edit preserves the saved value.

Migration 0065 adds the optional `st_users.membership_validity` range. TM2
member pricing requires member status and membership validity on the event's
local start date. The range includes its start and excludes its end. Existing
accounts have no dates until configured. TM2 membership terms can retain
purchase history, with the shared user range supplying pricing eligibility.
The disposable release fixture adds one current and one expired synthetic
membership and a sample annual membership product with standard and youth
variants.

Migration 0066 adds explicit membership cycles with an overlap constraint and a
database quote function. Mid-cycle joins pay the fraction of calendar days
remaining. A quote for the immediately following cycle starts at its boundary
and uses the full variant price. The function uses exact numeric arithmetic and
returns minor units. The caller provides the club's local date.

Migration 0067 grants Admin and SysAdmin any-scope GET and POST through the
`tm2MembershipCycles` capability. The protected `/tm2/membership-cycles` API
lists and creates date ranges. The API runtime role needs only SELECT and
INSERT for this table and USAGE on the TM2 schema. Existing cycles are
immutable through the API. The Administrator menu includes a cycle list and
date form. Checkout integration and payment finalization are pending.

Migration 0068 adds an account-scoped `GET /tm2/membership-offers` capability.
The API supplies the signed-in account ID and uses the Auckland calendar date
for membership quotes. It filters out overlapping paid coverage and checks
product visibility and age eligibility. The runtime receives execute permission
on the database function without direct catalogue access. This read route is the
pricing input for purchase checkout.

Migration 0069 provides an immutable purchase quote and transactional payment
finalization. It serializes purchase preparation and payment finalization by
account, validates the settled amount, currency and payment time, and records
one term per purchase. Contiguous terms extend shared membership validity.
Where terms are separated by a gap, evaluate paid terms individually so the
gap never qualifies for member pricing.

Migration 0070 exposes the restricted checkout operations to the runtime role.
The member menu lists offers and starts card checkout. Stripe retries use a
purchase-specific idempotency key, and signed membership events use the
membership ledger. Verified expiry releases the pending purchase. The later
TM2 checkout recovery worker also handles missing responses and webhooks.

Card checkout closes new membership attempts during the last 31 minutes of
the local day so Stripe can open a session before the quote expires at midnight.

Stock pools track physical capacity independently of pricing variants.
Exclusive event dates reserve the product, while dated participant lines
determine usage and charges. Eligibility uses age and dated membership at the
event start. Participant cancellation records preserve the penalty and refund
history. Questionnaire answers refer to the booking's pinned revision.

Migration 0071 adds the reservation transaction for dated products. It locks
the event and product, validates the selected variants, checks for direct
bookings, and writes the assignment and all reserved dates atomically. A
Friday-to-Sunday accommodation assignment reserves Friday and Saturday nights
across every price variant. Equipment day reservations include the last local
date when the event continues past midnight into that date. The direct-booking
stock claim still needs to enforce the same lock and dates.

Migration 0072 adds Admin and SysAdmin grants for the `tm2Events` capability.
`GET /tm2/events/admin` lists events, `POST /tm2/events/admin` creates a draft,
and `POST /tm2/events/admin/{id}/products` reserves a dated product. Draft
creation checks the leader's active account and membership on the local event
start date. A draft records its retention period, defaulting to six months.
This API increment precedes the event editor, publication and retention worker.

Migration 0073 adds Admin and SysAdmin grants for the `tm2Catalogue`
capability. The catalogue API publishes a new product, stock pools, variants,
security groups and rates in one transaction. Variants with distinct prices can
draw from the same pool. A conflicting rate rolls back the whole product. The
runtime lists and creates products through narrowly granted functions. The
Administrator menu lists products and publishes new products from a form with
stock pools and variants. The catalogue read grant also supplies visibility
groups and configured age bands. Existing product edits are pending.

Migration 0074 gives Admin and SysAdmin access to a separate TM2 questionnaire
library. The browser reuses the question editor and the server reuses the
question validation model. Publishing appends a revision and detects stale
edits. Events can be published through the event API after assigning a
required product and an active questionnaire revision. The event pins that
revision even after the library is edited or retired.

Migration 0075 supplies event editor choices and reserved product summaries
through restricted read functions. The Administrator menu can create an event
draft, reserve a product inline, and publish the event with a questionnaire
revision. Local form dates are interpreted in the event's time zone. The API
also continues to accept RFC3339 dates with explicit offsets.

Migration 0076 adds own-scope direct offers and drafts. Product visibility
and age and dated membership rules determine eligible variants. Direct
drafts record the accepted price and reject dates reserved for an event.
The stock transaction locks products in ascending ID order and checks the
shared pool across variants, including previously held and confirmed
bookings. Elapsed local hold times do not release capacity until the
checkout result is verified by the provider.

Migration 0077 gives TM2 bookings a separate checkout and payment record.
Members can save a direct booking under My TM2 Bookings, review the price,
then start Stripe checkout. Free bookings confirm without contacting Stripe.
Paid bookings keep their stock through retries. The signed webhook validates
the amount, currency and session before confirming the booking and writing
the payment once, or releasing the hold on verified expiry.

Migration 0078 lets members browse published events with open booking windows
and draft a booking for themselves, visible accounts, or guests. Participants
choose eligible variants and answer the event's pinned questionnaire. Age and
membership are evaluated on the local event start date. Each participant's
half-open dates determine their charge. Checkout rechecks eligibility before
claiming stock. Booking summaries exclude questionnaire answers.

Migration 0079 adds an audited questionnaire response view. Until the event
ends, the assigned leader can read answers for active, confirmed participants.
Afterward only the designated committee can read retained answers. The
period uses the event's local calendar and defaults to six months. The
committee can pause deletion by opening a dispute. The expiry job deletes
only response payloads and preserves the access log, participants, and
financial records. Draft answers stay out of the response view.

Migration 0080 adds per-participant cancellation. The owner reviews the fee
and refund before cancelling. Cancellations before the cutoff refund the
full participant charge. The configured percentage applies from the cutoff
until the start, then the full fee applies. The event committee can record
a lower agreed fee for a cancellation at or after the start. Cancellation
releases that participant's capacity and preserves the rest of the booking.
Refunds are queued against the original payment under the same booking lock.
The worker matches provider refunds to the original payment intent and
recovers lost responses using an operation key.

Migration 0081 reconciles pending membership and event or direct booking
checkout attempts. It records the provider session when available, or
looks it up by the frozen attempt and creation window after a lost response.
Recovery verifies the provider amount, currency, and captured payment time.
A complete provider search can release an unattached attempt after expiry and
the grace period. Membership terms that cost zero confirm without Stripe.

Migration 0082 handles exact positive membership fees below NZ$0.50. The
member receives a manual payment reference and the prorated amount remains
unchanged. An administrator records the exact amount, date received, and
unique deposit reference. The same transaction records the payment and
updates membership validity. The manual queue is separate from Stripe
checkout recovery.

The schema migrations require an API cutover and runtime grant refresh.

### Agreed TM2 operating policies

- Seed any-scope management grants for the built-in Admin and SysAdmin groups
  as TM2 routes become available. Committee membership and the relevant
  capability control post-event access to sensitive responses and negotiated
  refund exceptions, independently of general administration grants.
- A participant cancellation at or after event start carries the full fee.
  A committee member can record an exception and authorize a refund with an
  audit record of the actor, reason, and amount.
- Retain sensitive answers for six months after event end by default. Make
  the period configurable, suspend deletion while a dispute is open, and
  resume expiry review when it closes. Preserve booking and financial history
  when expired questionnaire answers are deleted.

## 12. Keeping future sessions consistent

1. Read `AGENTS.md`, this quick context and the section relevant to the task. Open
   detailed runbooks/source only as needed; do not reconstruct the entire chat history.
2. Check branch/worktree state and preserve unrelated changes. Treat historical
   deployment/test observations as dated evidence, not current environment state.
3. Keep changes within the established handler/service/store/gateway boundaries.
4. Record new decisions here with a stable ID, reason, affected boundaries and whether
   they are implemented or proposed. Mark superseded decisions explicitly.
5. Update migration requirements, compatibility notes, tests actually run and remaining
   limitations with the implementation. Keep secrets and real user data out of examples.
6. For future architecture reviews, distinguish completed fixes from new findings,
   residual compatibility code and external operational acceptance work.
