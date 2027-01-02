# Trip Manager development instructions

Status: proposed for owner review.

## Architecture context for future sessions

Read [ARCHITECTURE.md](ARCHITECTURE.md) before architectural work. It records the current boundaries, accepted decisions, completed migrations, remaining weaknesses and verification/rollout guidance. Read only the relevant linked runbooks after that; treat deployment observations as dated checkpoints and recheck the current environment.

## Scope and working approach

- These instructions apply throughout this repository. Follow more specific instructions in nested `AGENTS.md` files when present.
- Keep changes focused on the requested task. Do not turn a bug fix into a broad architectural rewrite.
- For analysis or review requests, leave application files unchanged unless edits are requested.
- Preserve unrelated local changes. Do not reset the working tree, rewrite history, or change global Git configuration to work around environment issues.
- Do not deploy, run destructive migrations, or alter live data unless the user has authorized that operation. Prepare reviewable code and SQL first.

## Project map

- `api-server/`: Go module `api-server/v2`; API entry point is `main.go`.
- `api-server/app/appCore/`: startup, environment settings, database connection, and shared dependencies.
- `api-server/localHandlers/`: Gorilla mux routes, HTTP handlers, and request helpers.
- `api-server/modelMethods/`: SQL helpers and resource stores.
- `api-server/app/services/`: authentication, booking/trip workflows, authenticated finance commands, checkout/refund orchestration and operational visibility. Keep SQL in resource stores or transactional ledger commands.
- `api-server/models/`: database/domain structs; these are not automatically safe public response types.
- `api-server/app/gateways/`: PostgreSQL and external integrations, including Stripe, Gmail, and Google OAuth.
- `api-server/static/`: browser bootstrap HTML, CSS, and other static assets served by the API.
- `client1/`: separate Go module `client1/v2`, compiled to browser WASM using Go or TinyGo.
- `client1/app/`: Core app utilitites
- `client1/service/` and `client1/app/api/`: booking cache and API adapter; API DTOs sit below the service to avoid import cycles.
- `client1/views/`: DOM-based views; `client1/app/`: application state, events, and HTTP processing.
- `client2/`: Vue 3 replacement in development. Application source lives in `src/`, with separate design mockups in `mockups/`. See [build and checks](client2/README.md), [architecture](ARCHITECTURE.md#client2-web-application) and the [replacement plan](docs/client2/ROADMAP.md).
- `api-server/migrations/`: authoritative embedded, ordered PostgreSQL migrations with checksum tracking.
- `db-server/sql/postgreSQL/`: historical schema/dumps and alternative schemas; do not use these as the current migration mechanism.
- `Dockerfile.client1`: builds a frontend artifact image. `Dockerfile.apibuild`: builds the client from source by default, or consumes an explicitly selected artifact, and packages it with the API.
- `scripts/verify-release.ps1` and `.github/workflows/release-verification.yml`: current release checks.

## API and business logic

- Preserve existing routes, JSON fields, and response shapes unless the task explicitly changes the contract. Check affected WASM callers when changing the API.
- Register public endpoints deliberately. Keep application resources behind session authentication and capability checks.
- Prefer the separation demonstrated by `localHandlers/handlerTripDifficulty` and `modelMethods/tripdifficulty`: handlers handle HTTP, stores handle SQL, and services own multi-step business rules where needed.
- Simple resource handlers may call dedicated stores directly. Keep provider calls in gateways, checkout status coordination in the checkout service, and authentication rate-limit counter SQL in the authentication store.
- Keep Stripe event verification and HTTP responses at the webhook boundary. The checkout service owns payment eligibility, session attachment, and replay-safe finalization through the ledger.
- Keep Gmail reconnect, refresh, and credential replacement in the Gmail credentials service. Use the Gmail gateway for provider exchanges and require the existing any-scope credential PUT grant for reconnect.
- Keep site appearance publication and restore, Google sign-in account decisions, and authentication proof delivery in their application services.

- Do not expand HTTP-aware generic SQL helpers into a second business-logic layer. Refactor incrementally within the touched feature.
- Pass request context into database operations and external calls. Keep internal diagnostics out of client-facing errors.
- Use shared HTTP helpers for route IDs and request sessions. Use `RequiredSession` for the standard protected response and `SessionFromContext` when a session is optional or an endpoint has an established error response.
- For new or revised endpoints, use the shared JSON/error helpers where compatible with the existing contract. Validate IDs, body size, input values, and referenced records before mutation.
- Use server-side rules for booking prices, payment state, ownership, and administrative fields. Do not trust values merely because the UI prevents editing them.

## Authentication and authorization

- Identify built-in groups by the protected `st_group.system_key` when code needs their identity. Keep authorization based on grants and allow display-name edits.
- Keep Booking Status catalog access in the system administration policy. Member bookings obtain their status from the booking response.
- Preserve an active account with any-scope security group, membership, and grant management capabilities after security administration has been bootstrapped. Keep the check transactional across account, membership, and grant changes.

- Maintain supported grants, fresh-install templates and mandatory SysAdmin access in `api-server/app/authorization/scope.go`. Regenerate `client2/src/resources.ts` and `docs/permission-policy.csv` with `go run ./cmd/contracts` from the API module. Test protected routes against the registry. Add forward migrations for new immutable keys or required grants and verify the runtime policy. Keep display labels editable.
- Fresh installations use `tm-migrate -fresh-baseline` for the schema and administrative defaults. Existing installations preserve customised grants. The historical export `docs/admin-sysadmin-grants.csv` and script `scripts/seed-install-grants.sql` apply to the original 0039 snapshot.

- Current authentication uses email OTP, bcrypt password plus email OTP, and Google OAuth, converging on database-backed session cookies. README references to SRP or planned WebAuthn are not proof of active implementation.
- Permissions are grants for a resource, HTTP method, and access scope through user groups. `any` and `own` scopes have different record-access semantics.
- Middleware capability approval does not establish record ownership. Enforce scope for collection reads, single-record reads, nested routes, writes, and referenced parent records.
- Treat UI capabilities as presentation only. Every protected operation must be authorized on the server.
- Do not add permissions based only on role names or hardcoded group IDs when the capability model can express them.
- Protected routes declare capability metadata with `CapabilityRoute` or `AddRouteGroup`; `handlerAuth.setRestResource` reads the matched route declaration. Use the authentication store for grant lookups. Test the canonical resource and session requirement on nested, custom, and alias routes.
- Build authentication test fixtures through the current service and store. Keep regression coverage for token digests, purpose, expiry, single use, cancellation, and session revocation.
- Never log or return passwords, password hashes, session tokens, OTPs, OAuth codes, or secrets. Avoid logging complete user structs or authentication payloads.
- Apply the same logging rules in browser code. Signup diagnostics must omit the submitted profile and credentials.
- Hash passwords before any persistence, including pending-registration data. Use explicit request/response DTOs so sensitive model fields cannot be serialized accidentally.
- Stage the registration proof and hashed profile in one store write. Use the authentication service for login account lookup, password reset, and session revocation.
- Preserve the applicant’s privacy checkbox in pending email registration and account creation. Use the shared privacy control in signups and My Profile.
- Keep email signup details and verification as distinct steps. Show the delivery address, allow resend and email correction, and explain administrator activation before sign-in.
- Show password credentials, code verification, and password recovery one screen at a time. Offer resend and a return to sign-in from verification. Start Google popup session checks asynchronously so the browser can resolve fetch.
- Collect DOB on Client2 email and Google signup. Derive age groups from configured ranges. Keep profile and user previews read-only and allow saves if the range lookup fails. Give a blocked or expired Google signup an explicit recovery action. Treat verified signup as awaiting activation and confirm a real session before refreshing the signed-in UI.
- Use the same authentication store to discard undelivered proofs by purpose, digest, and owner. Bound that cleanup when the request has already ended.
- Preserve secure cookie attributes. Consume one-time authentication tokens atomically; bind OAuth state to the initiating browser and keep registration continuation separate from callback state.
- Issue and clear the session cookie through the shared host-only helper. Browser sessions follow the HTTPS hostname or LAN IP used to open Trip Manager. Test from a LAN IP with `HOST=localhost` and verify that the menu request recognizes the session.
- Compare usernames case-insensitively and preserve their stored capitalization. Migration 0036 enforces uniqueness across all account writes. Return a username-specific conflict for duplicate creates or edits.
- Offer a confirmed approval email action on active accounts to administrators with the users POST grant and any scope. Queue the fixed message through the notification outbox and deduplicate requests per account.

## PostgreSQL and financial integrity

- Use the [shared Cost Group and Fee Rate design](ARCHITECTURE.md#shared-cost-groups-and-fee-rates) introduced in 0085. Keep at_cost_groups and at_fee_rates as the pricing source. Preserve the scoped compatibility views and avoid grants on their backing tables. Use typed enum or lookup choices with a stored N/A value for inapplicable fields. Enforce valid choices and unique rate combinations in PostgreSQL. Keep eligibility, renewal, hire duration, and availability rules in their respective workflows.
- Verify price changes against original trip quotes and catalogue unit rates. Keep finalized payments, refunds, booking lines and purchased terms unchanged. Use is_member_on for dated decisions and the protected st_membership_policy mapping for the member status.
- Use parameterized SQL. Allowlist any dynamic identifiers or sort expressions; never interpolate user input into SQL.
- Prefer explicit selected columns over `SELECT *` in new queries. Add bounded pagination to potentially large collections when within scope.
- Use transactions for logically indivisible changes, including payment/refund records and derived booking payment status. Check commit errors and roll back failed transactions.
- Preserve a payment's booking and a refund's payment on edit. Show relationship selectors during creation and enforce the saved association in the ledger.
- Make payment callbacks retry-safe and idempotent. Validate webhook signatures and provider payment details before finalizing a booking.
- Use integer minor units or a consistent decimal representation for money. Make currency units explicit at gateway boundaries; avoid floating-point conversions.
- Add a clearly named migration for schema changes. Do not edit historical dumps as the migration mechanism or assume checked-in SQL matches a deployed database.
- Reserve migration numbers 0043 through 0061 for the removed booking experiment. Their exact checksums are accepted as historical ledger entries on existing databases.
- Use one application schema (normally `public`) from migration 0083. Keep TM2 events, inventory, bookings, financial records and questionnaire responses in `at_tm2_` tables. Share only account, permission and approved lookup records. Preserve the original `at_` tables and the optional `trial_` archive. Never match records across models by ID alone or grant the runtime access to the trial archive. Store non-overlapping age ranges in `et_user_age_groups.age` and evaluate age and dated membership at the event start.
- Manage age ranges through the existing any-scope Age Groups catalogue. Age-group edits that omit the range preserve it.
- Seed shared age ranges from the legacy age bands with each boundary birthday in the older band. Preserve configured ranges and leave overlapping categories such as Life outside the default age bands.
- For TM2 member pricing, require a member status and a shared `st_users.membership_validity` range that contains the event start date in the event's time zone. Keep fictional terms and membership prices in disposable test fixtures.
- Store TM2 membership cycles as non-overlapping half-open date ranges. Quote joins by calendar days remaining, round once in minor units, and quote the immediately following cycle at full price for advance renewals. Use the club's local date.
- Manage TM2 membership cycle listing and creation through the any-scope `tm2MembershipCycles` capability. Treat existing cycle dates as immutable until a safe correction workflow can protect paid terms.
- Resolve membership offers for the signed-in account. Apply product visibility, age-based variants, and existing paid coverage before quoting. Keep offer lookup free of payment or membership mutations.
- Freeze the accepted membership offer before creating a provider session. Finalize verified payments under the account lock, record one paid term per purchase, and extend contiguous shared coverage once. Preserve separate paid terms when coverage has a gap.
- Use the frozen purchase ID as the Stripe membership session idempotency key. Dispatch membership payment and expiry events only after verifying the existing Stripe webhook signature.
- Reconcile unsettled TM2 booking and membership attempts with bounded provider lookups. Match the frozen quote and captured payment time before settlement. Release an unattached attempt only after the provider search completes and the checkout window and grace period have elapsed.
- Keep exact positive NZD membership fees below 50 minor units in the manual payment workflow. Issue a reference to the member and require an Admin or SysAdmin with the any-scope manual payment grant to record the exact amount, received date, and unique deposit reference before granting membership.
- Reserve an event product across all variants. Lock the product before reserving event dates or claiming stock in a booking. Reject event allocation when a confirmed direct booking or an active direct hold already uses those dates.
- Require the any-scope `tm2Events` capability to list or create event drafts and assign event products. Validate the leader's active account and membership on the event start and store the configured response retention with the event.
- Use the any-scope `tm2Catalogue` capability to administer products, pools, variants, visibility and rate assignments. Publish the initial catalogue record and its variants atomically.
- Load catalogue visibility groups and configured age bands through the catalogue read capability before opening the product form.
- Keep TM2's questionnaire definitions in its own revision library. Publish an event only once it has a required dated product, an eligible leader, an active questionnaire revision, and a booking window that has not ended.
- Load event administration choices under the event read capability. Interpret local event editor times in the selected event time zone and require an explicit offset for ambiguous wall-clock times.
- Scope TM2 offers and draft bookings to the signed-in account. Check direct booking dates against event reservations, and hold capacity across rate variants using product locks in ascending ID order. Preserve pending stock until verified provider expiry.
- Settle a TM2 booking and its payment in one transaction. Reuse the pending attempt on checkout retries and use a distinct Stripe metadata key for TM2 bookings.
- Resolve eligible TM2 event variants per participant at the event's local start date, validate each participant's pinned questionnaire, and charge only the booked days or nights. Recheck eligibility before holding the booking for checkout.
- Give the built-in Admin and SysAdmin groups any-scope TM2 administration grants for supported routes. Keep post-event questionnaire access and negotiated cancellation exceptions under separate committee permissions.
- At or after the event starts, charge the full fee for a cancelled participant unless an authorized committee member approves and records an exception. Default questionnaire-answer retention to six months after the event ends, make the period configurable, and pause deletion during an open dispute.
- Allow only the assigned TM2 event leader to read active participants' answers before the event ends. After that boundary, require membership in the event's named committee group. Audit reads, send responses with no-store caching, and delete only expired answer payloads in bounded batches.
- Cancel TM2 event bookings one participant at a time, under the booking lock. Recheck the displayed penalty before mutation, release the participant's stock, and queue at most the participant's refundable amount against the original payment. Require the designated committee group and a recorded reason for an exception after the event starts.
- Explain migration ordering, compatibility, and data impact. Verify constraints and migrations against a disposable database when needed; never use production data as a test fixture.
- Declare a migration compatibility floor in `migrations.compatibleSince` only after verifying that every supported API release from that floor onward can run against the expanded schema. Without a declaration, coordinate the migration and API cutover. Migration 0033 introduces the ledger column and requires a cutover from earlier binaries.
- For versioned full edits, return the current version on reads and require it on updates. Check it inside the write transaction or update predicate and return HTTP 409 with code stale_record when it is missing or stale. Preserve the browser edits and offer confirmed reload.
- Manage reusable questionnaires under the any-scope questionnaires capability. Trips may assign a published revision. Pin that revision on booking creation and when the draft changes trips. Validate the participant form and checkout against the booking's pinned revision. Store the exact revision ID beside each participant's answers and keep details out of general roster responses.
- Keep published questionnaire definitions immutable and preserve references from participant answers and their archives. Use created and modified as audit metadata. Use the revision ID to resolve the form a participant answered.
- Group Booking was retired in migration 0041. Verify existing group associations and back up the target before a coordinated deployment of migrations 0041 and 0042.
- Migration 0034 also requires edit versions for security group definitions, grants, and memberships. Regenerate the API and WASM contracts when changing their DTOs.
- Do not delete bookings, users, payment history, or refund history to simplify referential-integrity problems.

## Client2 web application

- Keep Client2 development and all required Go API, migration and packaging changes on `codex/client2`. Leave the existing Client1 and API baseline on `codex/project-improvements` unchanged.
- Build the replacement UI in `client2/` with Vue 3, TypeScript and Vite. Preserve the working Client1 build as a reference during development. The replacement release must work without Client1 or WASM and include its matching API changes.
- Keep [feature decisions](docs/client2/FEATURES.md) and [design guidance](docs/client2/DESIGN.md) aligned with owner review. Regenerate the mockup register with `./scripts/sync-client2-register.ps1` after editing the feature register and verify with `-Check`.
- Use Vuetify as the single UI framework. Use its Material Design components, Layout and Grid, shared defaults, utilities and CSS variables. Use Google's official Material Icons. Keep club branding configurable through the existing Appearance settings.
- Use Vue Router for navigation, Pinia for shared application state and TanStack Vue Query for server data. Keep unsaved form edits local to the editor. Clear account-specific state and cached data on logout or account change.
- Use the configured API prefix and existing same-origin session cookies. Base visible actions on resource, HTTP method and scope. Keep authorization and ownership checks on the server. Discuss proposed changes to authentication, permissions or API contracts with the owner before implementing them.
- Use open-source dependencies and assets with no required licence fees or subscriptions. Prefer MIT, Apache 2.0, BSD or ISC. Self-host fonts and icons. Review direct and transitive licences on addition or upgrade, retain required notices, and discuss exceptions or costs with the owner in advance.
- Verify responsive layouts at desktop and narrow widths, keyboard navigation, focus visibility and permission-dependent actions. Report client2 checks separately from client1 WASM checks.
- Run `npm ci`, `npm test`, `npm run build` and `npm run test:browser` in `client2/`. The browser check needs Edge or a configured Chromium channel. Keep generated `api-server/client2-dist/` out of source control.

## WASM frontend

- Match existing capability names case-insensitively when seeding Appearance grants on adopted databases. Keep Appearance publication behind the dedicated siteAppearance any-scope capability. Validate typed settings and image uploads before appending a revision. Preserve the user's edit version on conflicts.
- Exercise appearance preview, publication, public branding, restore, and authorization on the disposable release-smoke stack. Check desktop and narrow widths with a visibly different palette.
- Load the published appearance stylesheet in all browser entry points. Keep the built-in appearance usable if the published settings are unavailable.
- Use shared theme variables for visual states in public pages and WASM views. Keep status labels and keyboard focus visible when changing colors.

- Make top-level record summaries expandable when opening the row reveals related records. Put the triangle and summary in the same keyboard-focusable disclosure and synchronize its expanded state with the controlled panel. Keep the triangle decorative. Use the shared administration disclosure or the booking card's native summary.
- Use plain rows for system catalogs and other lists that show only the record itself. Load related lists through the disclosure. Keep Edit, Delete, and workflow actions visible and independent of the disclosure. Preserve capability checks and inline edit placement.

- Show existing-record editors directly under the selected administration row. Keep Add at the top of the list, keep lookup failures and retries with the selected row, and return focus to its action on Cancel. Shared editors must confirm before replacing unsaved edits.

- Use shared administration record, form, and disclosure styles. Label create actions with the record name. Keep Close page available and confirm before discarding edits.
- Align administration rows to the shared content width and put row actions in a wrapping group. Check form spacing and row alignment at desktop and narrow widths in Chromium.

- Use the shared member form and card styles for sign-in, registration, recovery, and profile forms. Reuse the booking field grid for paired controls, keep labels and validation associated with their controls, and preserve authentication and verification flows when changing presentation.

- In the member Trip List, keep the selected month, trip type, and grade in the schedule URL. Apply the filters to the full result before pagination. Keep participant rosters lazy and under the existing report access policy.

- Keep WASM browser code in `client1/`; preserve compatibility with both configured Go and TinyGo builds when changing shared frontend paths.
- Use `httpProcessor.FindAPIError` for typed API errors in WASM. The pinned TinyGo toolchain lacks the interface reflection needed by `errors.As`.
- Use the existing view, event, and HTTP abstractions before adding alternatives. Keep validation that protects data integrity on the server as well as in the UI.
- Release `js.Func` callbacks and remove event listeners when their owning view is destroyed. Handle fetch failures, response-body failures, and cancellation without leaving blocked waits.
- Manage group memberships under the selected row in Users. Keep the membership API and version checks. Check custom membership administrators have any-scope GET on Users and Security Group before rolling out the removal of the standalone menu.
- Use the expanded group as the grant's group in Security Group. In payment- and booking-specific finance views, display the related record as read-only and use that ID when saving. Keep selectors in the standalone finance workflows.
- Filter nested Trip Cost lists by the selected group in the store before applying pagination.

- Keep inline membership edits bound to their own record version and select element. Give each form unique control IDs and focus the select when opening it.
- Do not introduce additional localhost assumptions. Prefer same-origin or configurable API addressing when working on deployment configuration.
- Keep `main.wasm` paired with the `wasm_exec.js` supplied by the compiler that built it. Never hand-edit generated artifacts.
- Build TinyGo browser artifacts with `-no-debug` in both Docker entry points. The API image precompresses the selected WASM with gzip. Verify that HTTPS serves the compressed representation and the identity fallback with `application/wasm`, `Vary: Accept-Encoding`, and distinct ETags.
- Check affected menus, forms, and capability-dependent actions when changing API contracts or permissions. Use action metadata and the shared pending helper to disable actions on rows being refreshed.
- Load required dropdown data before rendering edit forms. Cancel obsolete loads on hide or reset and expose a retry on failure. Use the shared screen-reader status announcement for operation results and keep transient editor state local to each view.
- Load trip editor choices through the trips read capability. Keep the configuration catalog screens and their grants separate from these choices.
- Load account and membership status choices through the users read capability in the user editor.
- For admin record selectors, use the shared selection helper after populating options and after replacing search results. Restore the saved ID, including valid zero-valued statuses. Show **Not set** for optional empty fields, require an explicit choice for new required fields, and block submission when a saved choice is unavailable until the operator resolves it. Preserve deliberate defaults and known parent records supplied by the workflow.
- Sort name-based dropdown choices case-insensitively by their displayed labels. Keep prompts and deliberately pinned defaults above the choices. Sort complete lookup results before rendering and capped people searches before the database limit. Break duplicate trip names by departure date and preserve the selected trip. Keep calendar order and authored questionnaire choice order.
- In My Bookings, use the shared Trip List period, month, trip type, and grade controls. Default to Past trips. Keep these URL selections separate from Trip List and apply trip filters to the owned bookings before pagination.
- In My Bookings, offer **Cancel draft** with confirmation and keep **Back to My Bookings** available throughout the booking steps. Returning to the list keeps saved work and confirms before discarding unsaved changes. Preserve checkout and payment records.
- In My Bookings, load Trip choices through the paginated `GET /myBookings/trips` lookup when opening the form. It uses the My Bookings read grant and returns only trip IDs, names, and dates. Show load failures and retries in the form. Restore the saved trip on Edit and Back. On a draft trip change, validate the destination dates, keep participants, and archive previous answers with their trip and revision. Retain participant viewing for locked bookings. Payment history keeps ordinary booking and participant mutations locked even after a full refund.
- Keep Make Booking's Add Person picker as a single input with keyboard- and pointer-selectable suggestions. Use the booking-scoped lookup, debounce typing, and cancel superseded searches. Keep the selected person ID separate from the display text, clear it when the text changes, and require a valid selection before submission. Populate the participant name and membership category from the selection, and display the account member code read-only. When replacing a participant on a draft, collect fresh details and answers and write the replacement atomically.
- Use the shared booking card, field grid, and action styles for My Bookings and the participant form. Keep participant fields grouped by purpose, present the trip and dates through the guided steps, and retain read-only participant viewing on locked bookings.

## Docker and configuration

- For a fresh database, follow `docs/fresh-install.md` to apply migrations, verify runtime access, and bootstrap a named, verified SysAdmin account.

- Read the module files and Dockerfiles for current toolchain versions; do not upgrade dependencies or base images incidentally.
- `CLIENT_BUILDER` selects `go-builder` or `tinygo-builder`. `CLIENT_IMAGE` can override the default source-built client with a prebuilt artifact consumed by the API image. For published builds, use an immutable client digest and verify that the artifact labels match the requested compiler and source revision.
- Runtime database settings are `DATA_SOURCE` or the supported `DB_*` fallback. Compose uses DB_* settings unless TM_API_DATA_SOURCE is supplied. Set TM_DB_SSLMODE for Compose DB_* connections. Require certificate and hostname verification for remote PostgreSQL. Forwarding headers require TRUSTED_PROXY_CIDRS.
- Do not add secrets, private keys, credentials, tokens, or real user data to source control, image layers, logs, or test fixtures. Prefer runtime secret injection for deployment changes.
- Keep database/Adminer/debugger exposure limited to the intended environment. Do not enable development authentication behavior in production.
- In development, set `DEV_MODE=true` and `EMAIL_DEV_MODE_ADDR` to one valid test inbox in `api-server/.env`. Route all application email, including password resets, through that inbox and use it for new Stripe Checkout customer email. Fail startup if the development inbox is missing or invalid. For production, set `DEV_MODE=false` and leave `EMAIL_DEV_MODE_ADDR` unset or empty.
- Select the Docker final, interactive, or debug target explicitly. Keep base-image digests pinned and refresh them through tested changes. Test the assembled API image. For an authorized release, prepare and verify the new image before applying pending migrations, then verify the running image, API readiness, and operational checks. Use the release runbook for the deployment sequence.
- Run the release database preflight with the candidate image and target runtime credentials. Use `tm-migrate -check-runtime` for a read-only schema and effective grant check. Record provider and alert acceptance separately for the target.

## Verification

- Run commands from the appropriate module directory; the repository root is not a Go module.
- Format changed Go files with `gofmt`.
- For API changes, run relevant package tests, then `go test ./...` from `api-server/` when feasible. Use `go vet ./...` when appropriate for the change.
- Add meaningful regression tests for authorization, financial transitions, validation, and failures. Ownership tests should include another user's records and nested endpoints.
- Frontend packages depend on `syscall/js`; a host-native `go test ./...` is not a substitute for a WASM build and browser verification.
- In the Chromium release checks, retry a read-only UI poll when navigation replaces the execution context. Surface other browser protocol failures.
- Current release verification from the repository root on PowerShell is:

  ```powershell
  ./scripts/verify-release.ps1
  ```

  This builds both Go and TinyGo clients, runs all WASM package tests and API/PostgreSQL integration tests, and verifies the packaged runtime with synthetic OTP login, ownership checks, Chromium booking autocomplete, and graceful shutdown. It requires Docker and dependency access. External mail, Google accounts, and Stripe charges are not exercised.
- To build the standard Go client artifact separately:

  ```powershell
  docker build -f Dockerfile.client1 --build-arg CLIENT_BUILDER=go-builder -t tm-client1-wasm:go-dev .
  ```

- For Docker changes, validate affected targets and artifact wiring. For schema changes, verify migration application and relevant queries against a disposable PostgreSQL instance.
- Report what changed, which checks actually ran, their results, and any checks blocked by the environment. Do not describe unrun tests or inferred runtime behavior as verified.
