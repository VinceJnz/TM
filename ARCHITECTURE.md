# Trip Manager architecture and decision guide

Last reviewed: **23 November 2026**. Source checkpoint: `23bcf5e` on
`codex/project-improvements`.

This is the primary architecture handoff for future project sessions. It describes
implemented behavior, accepted decisions and known limitations. Read [AGENTS.md](AGENTS.md)
for development instructions. Source code and migration history take precedence
if this guide drifts; update the guide when resolving that drift.

## Quick context for a new session

- This is a **layered Go monolith with a Go/TinyGo WASM browser client**, backed by
  PostgreSQL. A microservice or JavaScript-framework rewrite is not an agreed goal.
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
| [`api-server/static/`](api-server/static/) | Browser bootstrap, styles, runtime configuration integration and packaged WASM assets |

The repository root is not a Go module. `api-server/` and `client1/` are separate
modules. Historical SQL under `db-server/sql/postgreSQL/` is not the authoritative
migration mechanism.

## 2. Go API and routing

Migration 0038 assigns stable keys to built-in security groups by their existing names. The menu display order and default account-review recipients use those keys. PostgreSQL protects keys and keyed groups, while memberships and capability grants continue to reference the group's numeric ID.

Migration 0039 protects against security administration lockout. Once an active account has all twelve any-scope CRUD grants for security groups, memberships, and grants, PostgreSQL checks affected changes at commit. A database-owned row serializes the checks. Fresh installations can create their first administrator before the protection activates.

The [Admin and SysAdmin grant export](docs/admin-sysadmin-grants.csv) captures the local configuration on 28 November 2026 for fresh-install review. The export contains 22 Admin grants and 155 SysAdmin grants. Booking Status appears under System Administrator and the captured Admin grants omit that resource.

The fresh-install grant script seeds 22 Admin and 108 SysAdmin grants by stable group key. It filters legacy methods and route aliases from the snapshot, removes the baseline member Booking Status grant, and requires an installation with no registered accounts.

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

### Proposed shared Cost Groups and Fee Rates

The [parallel booking system](#11-parallel-booking-system) uses explicit product variants as its pricing direction. The Cost Group design below records the earlier proposal and existing rate data that can seed the new catalogue.

Use a shared Cost Group lookup and a typed Fee Rate table for trip fees, membership dues, and equipment hire. A Cost Group belongs to a fee type and identifies a rate schedule. Multiple trips, membership offerings, or hire items can share a group of the appropriate type. Enforce that type when assigning a group.

Each fee rate belongs to a Cost Group and records its amount, currency, charging unit, and applicable pricing choices. Use enum values or foreign keys to lookup records for all choice fields. For inapplicable choices, store a defined `N/A` enum value or the ID of a reserved `N/A` lookup record. Keep those records protected and exclude them from unrelated selectors. The fee editor fills in `N/A` based on fee type, and PostgreSQL enforces which fields require `N/A` or an applicable choice. A fallback such as `Any season`, if introduced, has its own value and explicit matching priority.

| Fee type | Example Cost Group | Member status | Age group | Season | Charging unit |
|---|---|---|---|---|---|
| Trip | Standard weekend | Member | Adult | Summer | Per participant |
| Membership | Annual membership | N/A | Adult | N/A | Per term |
| Equipment hire | Standard tent hire | Member | N/A | N/A | Per item per day |

Enforce unique pricing combinations within a group. If rates have effective periods, prevent overlapping periods for the same combination. One Fees screen can manage the shared register and show the choices relevant to each type. Keep trip eligibility, membership renewal, and hire availability and billable duration in their respective workflows. Each workflow can produce a common charge line. Preserve the description, quantity, unit price, and currency on confirmed charges.

The existing Trip Cost Groups and Trip Costs are the starting point for migration. Carry over group assignments and rates, then compare booking quotes before switching pricing reads and writes to the shared model. Preserve finalized financial records. This design is for future implementation.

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

Signup collects both birth date and age group because the configured age
bands can overlap. The server checks the applicant's selected group against
the date of birth.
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
than a compiled localhost address. Browser code belongs in `client1/`; do not hand-edit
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

## 10. Keeping future sessions consistent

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

## 11. Parallel booking system

The replacement booking area lives alongside the current workflows until the owner requests retirement. It shares accounts, sessions, and grant infrastructure. The new store uses schema-qualified SQL in `booking_v2` for the default `public` installation. Installations with separate application schemas use a deterministic companion namespace for each application schema.

### First milestone

Migration 0043 adds trips and attendance plus separate `bookingV2` and `bookingV2Organiser` capabilities. The **Bookings (New)** menu lists free day trips and the member’s attendance. **Trips (New)** lets an organiser publish a trip as its leader, enter fitness and gear requirements, and load a roster. Own-scope roster access is restricted to the assigned leader. Each member can confirm their own attendance once or cancel it. This milestone supports self-booking and display of requirements. The current booking, pricing, and checkout paths remain available.

Apply the pending booking migrations with the migration owner, grant the configured runtime role access, and verify that role with `tm-migrate -check-runtime` before replacing the API image. These migrations have no declared compatibility floor. Coordinate the schema upgrade and API replacement. The release smoke uses synthetic trips and checks both navigation and confirmation.

Release verification passed on 1 December 2026 with standard Go and TinyGo builds, WASM tests, Linux API and PostgreSQL 17 tests, runtime grant checks, and Chromium against the packaged API. Chromium confirmed free-trip attendance through the new menu and exercised the current booking screens in the same session. The organiser API published a trip and returned its roster on the disposable stack.

Migration 0044 renames the parallel trip and attendance tables to `at_trips` and `at_trip_attendance`. It preserves existing IDs and attendance and backfills each day trip with equal start and end dates. Trip publication accepts a date range, and members see the range before confirming. Joining closes after the start date in New Zealand time. The PostgreSQL migration and attendance tests passed, including the backfill and date-order constraint. The standard Go WASM build passed.

Use the current workflows as the functional baseline for member search, participant forms, roster visibility, access scopes, review, voucher redemption, and payment recovery. Carry forward these agreed differences:

- Require a trip leader. Free attendance confirms without a payment. Show fitness and gear requirements before booking and allow an organiser to require participant acknowledgements.
- A trip can set aside lodge capacity for individual guests to book by night. Equipment reservations belong to the hirer and can use the trip for context and suggested dates.
- Customers choose product variants. The server checks eligibility, availability, and the effective price. Preserve finalized quote lines and use vouchers for discounts.
- Keep the current and replacement interfaces available under separate capabilities until the owner requests the cutover.

Migration 0045 records the booking owner on each attendance row and backfills existing self-bookings. Members can search for registered participants using the trip-scoped lookup, which follows the current member privacy rule. Confirmation commits all selected places in one transaction. A unique trip and participant pair prevents duplicate places. The booking owner can cancel the places they booked. An organiser can set a participant limit and require the booker to acknowledge the fitness and gear requirements for everyone selected. Confirmation records the acknowledgement on each place and serializes confirmations for the trip before checking capacity.

Migration 0046 adds a dedicated inventory capability and catalogue for lodge beds and hire stock. Organisers with inventory administration access can set aside part or all of a lodge for a trip. Each allocation is bounded by the trip dates and all competing allocations are checked against stock on each night before commit.

Migration 0047 adds named lodge and equipment variants and an append-only schedule of prices in NZ cents. The inventory administrator can publish a night rate for lodge stock or a day or week rate for equipment, with an optional members-only restriction.

Migration 0048 adds member-owned lodge and equipment reservations. A member explicitly selects the variant and dates, then reviews a 30-minute quote that stores each charging unit and its rate. Independent hires belong to the hirer. Lodge reservations use general stock or draw from an allocation for a trip the guest is attending. Confirmation rechecks stock against both allocations and confirmed reservations. Only an explicitly zero-priced quote can be confirmed through the free path.

Migration 0049 adds separate inventory checkout attempts and payments. It holds stock before contacting the existing Stripe gateway, reuses the stored request on retry and confirms each verified payment once. The signed webhook dispatches inventory attempts to the inventory checkout service. Recovery checks the provider and releases stock after an authoritative expiry. Migration 0050 adds fixed or percentage inventory vouchers, optional variant restrictions, expiry dates and use limits. A used discount stays attached to the quote and its redemption history.

Migration 0051 adds a separate payments view and provider refund records for reservations. Finance staff enter a refund reference, and the service verifies that it succeeded against the original Stripe session before recording it. Replays are idempotent, partial refunds preserve the reservation, and a full verified refund releases the stock.

Migration 0052 lets inventory variants use the existing membership categories, age groups, and seasons. The selected variant must apply to every booked date. A visitor can make separate reservations when their dates span multiple seasons.

Migration 0053 lets the inventory administrator release unused beds from an allocation. Existing confirmed stays and payment holds keep consuming the underlying lodge stock. An organiser can publish a replacement allocation within the remaining nightly capacity.

The focused PostgreSQL suite verified quote ownership, stock holds and release, signed payment replay and amount checks, voucher use limits, partial and full refund accounting, and seasonal eligibility. The signed payment test uses synthetic evidence. The workstation has Stripe test mode enabled and currently needs a webhook signing secret for automatic local delivery.

Migration 0054 publishes individual, couple, family, youth, and life membership plans. Annual plans cover one year and can be renewed from the previous end date. A life plan has no end date or automatic renewal. Member orders share the payment and voucher machinery while storing coverage separately from lodge and hire stock. Confirmed coverage permits members-only inventory variants without changing the legacy membership status.

Migration 0055 adds explicit trip-entry variants. A trip can keep direct free confirmation or require an entry variant. A quote covers the selected participants at the chosen per-person rate. Checkout holds capacity, and only confirmed places are shown on the roster. Verified expiry or a full refund releases the held places.

Migration 0056 adds optional leader approval. Members can withdraw a waiting request before payment. An assigned leader with the organiser capability, or an any-scope organiser, can approve or decline requests. Approval confirms zero-priced attendance immediately when capacity is available. For paid entry it opens a 24-hour price review before checkout and the payment hold.

The finance view lists open checkout attempts and lets any-scope finance staff check provider status. Operator reconciliation uses the same verified transition as customer and automated recovery.

Focused PostgreSQL checks on 2 December 2026 passed for annual renewal, lifetime eligibility, paid trip capacity and roster confirmation, leader-scoped approval, and open checkout visibility. Go vet, the protected route checks, and the standard Go WASM build passed.

### Remaining milestones

- Keep one source of availability per physical inventory pool when retiring the current booking system.

- Verify the new checkout against Stripe test mode before workstation acceptance.
- Keep both interfaces available for workstation comparison. Retire current flows and consolidate schemas only after the owner requests replacement.

### Shared booking workspace and pricing administration

Bookings (New) brings Trip, Accommodation and Equipment into one workspace. It retains the existing Reservations (New) URL as a link to booking reviews. Trip attendance uses the trip workflow. From a joined trip, members can book accommodation or hire equipment with suggested dates. Allocated beds are offered to confirmed attendees.

Migration 0057 adds inventory categories, an accommodation location, and versioned edits for an offering's name, location and retirement status. It assigns existing records to Accommodation or Equipment and preserves their IDs, capacity, variants and allocations. Administrators can register more categories that use nightly accommodation or daily and weekly hire. A new booking rule requires a workflow implementation. Retired offerings remain available for administering and fulfilling existing orders.

Pricing (New) lists current rates by category and exposes inline publishing and rate history. It uses the existing inventory, organiser, and membership administration permissions. Inventory rates shown during selection apply to the first charge date. The quote applies the effective rate per charge date and displays the total and any voucher discount before confirmation. Trip entry rates can be scheduled from an effective date and apply when quoting in New Zealand time. Existing quotes retain their original amounts and price lines.

The release checks cover the 0057 backfill, stale offering edits, another organiser's rate permissions, and stored quote amounts across rate revisions. The Chromium smoke publishes NZ$35.50 per night through Pricing (New), then checks that a member sees the configured accommodation category, location, six beds, and an NZ$71.00 two-night total before checkout. The test uses disposable PostgreSQL and synthetic accounts.

On 2 December 2026 the API and PostgreSQL suites, Go vet, WASM tests, and final standard Go package passed. Both compilers built successfully. The final TinyGo package passed the booking and pricing browser scenarios and failed the later Appearance restore check. The standard Go package passed the full browser smoke and was selected for the workstation release.

### Trip editing and publication

Trip administration keeps editing, publication and entry pricing on each trip row. Existing trips start published. New trips can be saved as drafts or published with their initial rate. Unpublishing closes the trip to new attendance and trip-entry quotes while preserving current orders and allowing existing bookings to be managed. Republish the same trip after correcting its details.

Detail and publication changes use a shared trip version and require organiser write access for the assigned trip or any scope. Dates cannot move while the trip has active bookings or lodge allocations. Existing entries protect the booking and acknowledgement rules, and occupancy limits cannot fall below held or booked places. Rate changes append a new effective rate and preserve the price already quoted.

The parallel screens reuse the current trip administration list and inline editors, the schedule filter layout, and the My Bookings card summary and actions. Trip pricing is accessible on the trip row. Inventory and membership rates remain with their offerings and can also be reviewed in the cross-category Pricing list.

Migration 0058 adds the trip publication flag and edit version. It preserves existing trips as published and leaves orders, rates and allocations intact. Apply it with the migration role, refresh runtime grants and verify the role with the packaged image before starting the replacement API.

On 3 December 2026, the API and PostgreSQL tests, Go vet, and WASM package tests passed, and both frontend toolchains built. Chromium verified the shared booking summary, inline inventory and trip editors, narrow trip form layout, and draft, edit, pricing, publish and unpublish actions with synthetic data. The PostgreSQL regression verified that a quote created before unpublishing can still enter checkout at its original price.

### Trip prices and inventory corrections

Add trip shows an optional price per person. A positive amount creates the first entry option with the trip. Members see effective rates before opening a trip and can review the server quote before committing. Inventory variants use a description, SKU, and optional members-only access. Describe the intended season, age range, coverage and other terms in the description. The server calculates the quote using the variant’s charging unit and the rate’s optional seasonal range. Existing structured eligibility rules remain effective for older variants. Variant edits are versioned. Removing a variant closes it to new bookings while preserving existing orders. Inventory rates can be saved as drafts, published, or deleted while still drafts. Seasonal rates store recurring month and day ranges, including ranges that span New Year. Migration 0059 copies configured legacy ranges to existing seasonal rates without changing the season catalogue or saved quotes.

The optional description builder uses the existing season, membership, and age choices and the offering’s coverage units. It saves the generated description as text. Creation can save the variant and its initial price atomically. The SKU is unique among active variants.

On 3 December 2026, PostgreSQL integration tests verified legacy season range migration, SKU uniqueness, atomic creation, draft publication and deletion, and checkout at the saved price after variant retirement. The Go and TinyGo client builds, WASM package tests, and Chromium release checks passed. Chromium exercised the description builder, seasonal draft entry, variant editing and deletion, and price display before confirming trip entry. Apply 0059 with the migration role and verify the runtime grants before starting the new API.

### Trip inventory selection and rate feedback

The description builder restores unambiguous choices from current text and retains stable catalogue IDs in optional JSON metadata when an administrator uses the builder. Manual description text remains authoritative for display. Rate forms retain entered values on errors and show the saved rate on success, including effective and seasonal dates. The current rate remains the rate that applies today.

Migration 0060 adds trip inventory offers, booker-owned selections, and guest and eligibility fields on inventory orders. An organiser can attach catalogue variants to their assigned trip and define additional age-group or membership-category rules for that offer. Creating a lodge allocation also requires the inventory administration write grant. Variants can share the same allocation, or draw from general stock. Equipment uses shared stock. Removing an offer leaves the allocation and existing orders available for administration.

Members explicitly choose a variant for each participant and booking period. The options use catalogue and offer eligibility plus the published rates for the selected dates. Pricing previews are per unit and do not reserve stock. Choices are saved to the booker’s account so they can return after approval or payment. Confirmed attendance for the guest and ownership of the booked place are checked before creating an inventory price review. The inventory order records the guest and snapshots the offer’s eligibility rules. Checkout rechecks the guest, eligibility and stock against this order. The trip entry and inventory orders retain their own quotes, payments and history.

Verification on 3 December 2026 covered the embedded migrations, runtime grants, API and PostgreSQL integration tests, Go vet, both browser toolchains, the WASM package tests, and Chromium on the packaged Go client. The PostgreSQL regression exercised different participant profiles in one trip, private and unrelated participants, stored selections, and concurrent confirmation for the last bed. Chromium reopened the description dropdowns, retained rejected price values, confirmed a scheduled rate, added a cabin variant to a trip, and saved the member’s choice before attendance was confirmed. The checks used synthetic accounts and payment evidence. Apply 0060 with the migration role and verify the runtime grants before starting the replacement API.

### Item-level trip inventory

Trip organisers attach an inventory item once. Bookers choose among its active variants using the catalogue eligibility rules and the effective rates for the requested dates. New variants become available automatically. Lodge variants share the trip's allocations for the item. A stay covered by an active trip allocation draws from those beds. Other dates use general availability.

Migration 0061 groups earlier variant offers by trip and inventory item. It retains the old mappings for reference and keeps the existing allocation, selection and order records. The catalogue variant governs eligibility for new bookings. Existing quotes retain their original price, variant, and any eligibility rules recorded on the order.

Verification on 3 December 2026 covered migration backfill, catalogue eligibility across variants, and simultaneous attempts to confirm the last allocated bed. The API, PostgreSQL, Go vet, WASM and packaged Chromium checks passed. Chromium attached a cabin once and found both published variants, including a second one created after the attachment. Both Go and TinyGo client builds passed.
