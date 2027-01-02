# Client2 feature register

Review baseline for 30 December 2026. [Open the interactive catalogue](../../client2/mockups/trip-manager.html#start=roadmap&role=sysadmin) · [Review plan](ROADMAP.md) · [Component reference](DESIGN.md)

**Client2 replaces Client1.** The UI and required Go API changes ship together from `codex/client2`. No workflow can require the old browser client after cutover. Release and priority for each feature are proposals. **Interactive** means a local sample exercises the principal action. **Partial** means only an adjacent or incomplete workflow exists. **Gap** means there is no relevant mockup. For implementation progress see the [Client2 development notes](../../client2/README.md). Group Booking is already retired.

**Carry** preserves the existing workflow. **Improve** keeps the behaviour and revises its presentation. For later improvements the underlying active Client1 operations must still have a launch path in Client2. **New** identifies a proposed capability with no equivalent end-to-end Client1 workflow identified. Each source name is relative to [client1/views](../../client1/views/). Check [menu registration](../../client1/views/mainView/mainView.go) for standalone screens, then follow the nested editors. The [API handlers](../../api-server/localHandlers/) and [architecture decisions](../../ARCHITECTURE.md) govern actual access. A workspace name never authorises an operation.

**API review** identifies reuse candidates and contract questions for the matched server release. Confirm contract, authentication and grant changes with the owner before implementation. This file supplies the interactive catalogue. Preserve the C2 identifiers and field labels. After editing, run `./scripts/sync-client2-register.ps1` from the repository root. Use `-Check` to validate the register and its generated browser copy. Record confirmed choices separately in [the roadmap](ROADMAP.md). Browser decisions are working notes until reconciled with the owner.

## Index

| ID | Feature | Area | Proposed release | Client1 | Mockup |
|---|---|---|---|---|---|
| [C2-001](#c2-001) | Sessions and sign-in | Access | Initial release | Carry | Partial |
| [C2-002](#c2-002) | Event discovery and full details | Trips | Initial release | Improve | Interactive |
| [C2-003](#c2-003) | TM2 event bookings and guests | Bookings | Initial release | Improve | Interactive |
| [C2-004](#c2-004) | Equipment hire and direct bookings | Equipment | Initial release | Improve | Interactive |
| [C2-005](#c2-005) | Combined basket and payment | Finance | Initial release | New | Interactive |
| [C2-006](#c2-006) | Create independent trips in bulk | Trips | Initial release | New | Interactive |
| [C2-007](#c2-007) | Transport and carpooling | Operations | Longer term | New | Interactive |
| [C2-008](#c2-008) | Digital membership card | Membership | Longer term | New | Partial |
| [C2-009](#c2-009) | Registration and recovery | Access | Initial release | Carry | Partial |
| [C2-010](#c2-010) | Workspace navigation and permissions | Access | Initial release | Improve | Interactive |
| [C2-011](#c2-011) | Multi-day event administration | Trips | Initial release | Improve | Interactive |
| [C2-012](#c2-012) | Committee planning and individual leaders | Trips | Initial release | New | Interactive |
| [C2-013](#c2-013) | Participant search and questionnaire entry | Bookings | Initial release | Improve | Interactive |
| [C2-014](#c2-014) | Questionnaire libraries and revisions | Trips | Initial release | Carry | Partial |
| [C2-015](#c2-015) | Product catalogue and stock pools | Equipment | Initial release | Improve | Partial |
| [C2-016](#c2-016) | Booking checkout and payment status | Finance | Initial release | Carry | Interactive |
| [C2-017](#c2-017) | Membership offers, purchase and renewal | Membership | Initial release | Improve | Interactive |
| [C2-018](#c2-018) | Membership approval and trip prices | Membership | Initial release | New | Interactive |
| [C2-019](#c2-019) | Membership cycles | Membership | Initial release | Carry | Partial |
| [C2-020](#c2-020) | Manual membership deposits | Finance | Initial release | Carry | Interactive |
| [C2-021](#c2-021) | Participant cancellation and refunds | Bookings | Initial release | Carry | Interactive |
| [C2-022](#c2-022) | Committee cancellation exceptions | Bookings | Initial release | Carry | Gap |
| [C2-023](#c2-023) | Sensitive answers and disputes | Operations | Initial release | Carry | Partial |
| [C2-024](#c2-024) | Profile and privacy | Access | Initial release | Carry | Partial |
| [C2-025](#c2-025) | Public club pages | Access | Initial release | Improve | Partial |
| [C2-026](#c2-026) | Club appearance and illustration library | Experience | Initial release | Improve | Partial |
| [C2-027](#c2-027) | Account activation and user groups | Access | Initial release | Improve | Interactive |
| [C2-028](#c2-028) | Security policies and grants | Access | Initial release | Carry | Partial |
| [C2-029](#c2-029) | Account and trip reference lists | Access | Initial release | Carry | Partial |
| [C2-030](#c2-030) | Member home and my bookings | Experience | Initial release | Improve | Interactive |
| [C2-031](#c2-031) | Legacy trip administration and rosters | Legacy | Initial release | Carry | Partial |
| [C2-032](#c2-032) | Legacy My Bookings | Legacy | Initial release | Carry | Partial |
| [C2-033](#c2-033) | Legacy prices and cost groups | Legacy | Initial release | Carry | Partial |
| [C2-034](#c2-034) | Legacy payments and refunds | Legacy | Initial release | Carry | Partial |
| [C2-035](#c2-035) | Booking vouchers | Legacy | Initial release | Carry | Gap |
| [C2-036](#c2-036) | Gateway credentials and reconnect | Access | Initial release | Carry | Partial |
| [C2-037](#c2-037) | Retired Group Booking | Legacy | Retired | Retired | Gap |
| [C2-038](#c2-038) | Trip import and export | Trips | Initial release | New | Interactive |
| [C2-039](#c2-039) | Readiness and lifecycle | Trips | Later release | Improve | Interactive |
| [C2-040](#c2-040) | Weather and road changes | Operations | Later release | New | Interactive |
| [C2-041](#c2-041) | Bulk changes to existing trips | Trips | Later release | New | Interactive |
| [C2-042](#c2-042) | Assigned leader workspace | Operations | Later release | Improve | Interactive |
| [C2-043](#c2-043) | Safety, overdue returns and incidents | Operations | Later release | New | Interactive |
| [C2-044](#c2-044) | Equipment officer and stock calendar | Equipment | Later release | Improve | Interactive |
| [C2-045](#c2-045) | Equipment desk and QR labels | Equipment | Longer term | New | Interactive |
| [C2-046](#c2-046) | Treasurer and reconciliation | Finance | Later release | Improve | Interactive |
| [C2-047](#c2-047) | Optional club features | Operations | Later release | New | Interactive |
| [C2-048](#c2-048) | Reports and insights | Operations | Later release | Improve | Interactive |
| [C2-049](#c2-049) | Announcements and communications | Operations | Later release | Improve | Interactive |
| [C2-050](#c2-050) | Notification centre and reminders | Experience | Later release | New | Interactive |
| [C2-051](#c2-051) | Search, shortcuts and saved filters | Experience | Later release | Improve | Interactive |
| [C2-052](#c2-052) | Audit and operational history | Operations | Later release | New | Interactive |
| [C2-053](#c2-053) | Accessible forms and recovery | Experience | Initial release | Improve | Interactive |
| [C2-054](#c2-054) | Flexible booking and payment options | Finance | Longer term | New | Interactive |
| [C2-055](#c2-055) | Households and family profiles | Membership | Longer term | New | Interactive |
| [C2-056](#c2-056) | Maps and GPX | Experience | Longer term | New | Interactive |
| [C2-057](#c2-057) | Personal preferences and installation | Experience | Longer term | New | Interactive |
| [C2-058](#c2-058) | Waiting lists and promotion | Bookings | Later release | New | Partial |
| [C2-059](#c2-059) | Activity illustrations and branding assets | Experience | Longer term | New | Interactive |
| [C2-060](#c2-060) | Offline access and device loss | Operations | Longer term | New | Partial |

## Requirements and review questions

<a id="c2-001"></a>

### C2-001 · Sessions and sign-in

- **Area** Access
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** account/basicAuthLoginView account/logoutView account/oAuthLoginView
- **Mockup** Partial
- **Screen** login
- **Dependencies** —
- **Access** Public sign-in and authenticated session endpoints.
- **API review** Reuse session status, cookie, sign-in and logout. Verify account changes and expiry in multiple tabs.
- **Requirements** Keep email OTP, password plus OTP and Google sign-in. Reuse the host-only cookie and clear account data at logout or expiry.
- **Acceptance** Sign in, open two Client2 tabs and sign out. A protected request in the other tab clears private data and offers sign-in.
- **Owner question** Should an expired session return to the previous page after sign-in?

<a id="c2-002"></a>

### C2-002 · Event discovery and full details

- **Area** Trips
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** tripParticipantStatusReport tm2BookingView
- **Mockup** Interactive
- **Screen** trips
- **Dependencies** C2-001, C2-010
- **Access** tripsReport or tm2Bookings GET with the matching visibility rules.
- **API review** Check whether published event details, filters and availability can be read outside an open offer window. Add a scoped read if needed.
- **Requirements** Browse a calendar or list by activity, grade, month, date and availability. Open the full trip in a new tab with a Close action.
- **Acceptance** A weekend spanning two months appears on both dates and the original filters survive closing the details tab.
- **Owner question** Members can see advertised trips before the booking window opens.

<a id="c2-003"></a>

### C2-003 · TM2 event bookings and guests

- **Area** Bookings
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** tm2BookingView
- **Mockup** Interactive
- **Screen** people
- **Dependencies** C2-002, C2-013, C2-014
- **Access** tm2Bookings GET and POST for the signed-in account.
- **API review** Review guest representation, participant eligibility and pinned answers on event drafts. Confirm how a guest without an account can be quoted.
- **Requirements** Support self, visible accounts and guests. Collect dates and pinned answers per person and obtain a fresh quote before checkout.
- **Acceptance** With thousands of accounts, keyboard selection stays bounded. Adding an unregistered guest never creates a login.
- **Owner question** Which guest details are essential for a day trip?

<a id="c2-004"></a>

### C2-004 · Equipment hire and direct bookings

- **Area** Equipment
- **Proposal** Initial release
- **Priority** High
- **Client1** Improve
- **Sources** tm2BookingView tm2CatalogueView
- **Mockup** Interactive
- **Screen** gear
- **Dependencies** C2-001, C2-015
- **Access** tm2Bookings own offers and draft creation.
- **API review** Reuse direct offers, drafts and checkout. Verify availability across variants and collisions with dated event reservations.
- **Requirements** Choose dates and quantities, see stock and totals, respect event reservations and keep pending stock until provider expiry.
- **Acceptance** Two overlapping hire requests for the last tent cannot both confirm. Adjacent non-overlapping dates remain available.
- **Owner question** Which products use days and which use nights?

<a id="c2-005"></a>

### C2-005 · Combined basket and payment

- **Area** Finance
- **Proposal** Initial release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** basket
- **Dependencies** C2-003, C2-004, C2-016, C2-017, C2-018
- **Access** Signed-in purchaser. No combined checkout contract established.
- **API review** Design one frozen quote, line allocations, provider attempt, expiry and replay-safe settlement across booking and membership. Current checkouts are separate.
- **Requirements** Review trips, hire and membership together. Explain the pricing policy and any pending application before payment.
- **Acceptance** The example displays NZ$154 or NZ$139 according to approval and pricing. A blocked renewal can be removed without losing the other items.
- **Owner question** Can people pay for trips and hire separately while a membership decision is pending?

<a id="c2-006"></a>

### C2-006 · Create independent trips in bulk

- **Area** Trips
- **Proposal** Initial release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** series
- **Dependencies** C2-011, C2-012
- **Access** Any-scope tm2Events GET and POST for the editor and batch creation.
- **API review** Preview and commit use the same draft checks. Each result identifies a conflict or an independent saved draft.
- **Requirements** Choose the first start and finish, repeat period and total trip count including the first departure. Preview dates, skip conflicts and create independent drafts. Keep an optional end date.
- **Acceptance** Create nine ski weekends, skip one, then change one leader. The seven other drafts retain their own dates and contact.
- **Owner question** Create confirmed valid rows and report conflicts. Preview corrected rows before retrying.

<a id="c2-007"></a>

### C2-007 · Transport and carpooling

- **Area** Operations
- **Proposal** Longer term
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** transport
- **Dependencies** C2-003, C2-030
- **Access** Participants see their ride. Allocation and manifest access require a confirmed grant.
- **API review** Define ride offers, seat reservations and restricted manifest reads.
- **Requirements** Offer seats, request transport, choose pickup points and show contribution estimates and a printable manifest.
- **Acceptance** Fill a car, verify no extra seat can be allocated and check that another event has independent assignments.
- **Owner question** Who may see driver and passenger contact details?

<a id="c2-008"></a>

### C2-008 · Digital membership card

- **Area** Membership
- **Proposal** Longer term
- **Priority** Optional
- **Client1** New
- **Sources** —
- **Mockup** Partial
- **Screen** membershipHub
- **Dependencies** C2-017
- **Access** Member sees their own card. Verification is undecided.
- **API review** Check own membership details. Agree a minimal verification response before making codes scannable.
- **Requirements** Display a member code, name, category and expiry with an illustrative QR area. Keep verification separate from sign-in.
- **Acceptance** An expired membership is visibly different from a current one. A demo code cannot grant access.
- **Owner question** What information should a club volunteer see on scanning?

<a id="c2-009"></a>

### C2-009 · Registration and recovery

- **Area** Access
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** account/accountResetView account/oAuthRegistrationProcess account/oAuthRegistrationView
- **Mockup** Partial
- **Screen** login
- **Dependencies** C2-001
- **Access** Public registration and recovery endpoints with server proof checks.
- **API review** Reuse verification, registration continuation and recovery. Test resend, expiry and pending activation.
- **Requirements** Keep privacy consent, age selection, email verification, correction, resend, Google continuation, activation and recovery separate.
- **Acceptance** A failed proof allows retry. Registration awaiting activation never appears signed in.
- **Owner question** What guidance should applicants see while awaiting account activation?

<a id="c2-010"></a>

### C2-010 · Workspace navigation and permissions

- **Area** Access
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** mainView
- **Mockup** Interactive
- **Screen** home
- **Dependencies** C2-001
- **Access** Read menu identity and grants. Enforce resource, method, scope and ownership on the server.
- **API review** Reuse menu identity and capability reads. Check each workspace against available resource, method and scope combinations.
- **Requirements** Provide member, leader, equipment, treasurer, administration and system workspaces. Show only permitted actions.
- **Acceptance** A custom role with only own access cannot see another account by navigating directly. Switching contexts clears protected details.
- **Owner question** Which existing grants are sufficient for the two officer workspaces?

<a id="c2-011"></a>

### C2-011 · Multi-day event administration

- **Area** Trips
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** tm2EventAdminView
- **Mockup** Interactive
- **Screen** manage
- **Dependencies** C2-010, C2-014, C2-015
- **Access** tm2Events any GET and POST for existing editor choices, drafts, reservations and publication.
- **API review** Use versioned edits, reservation checks and direct, in-app leader notices for operational changes to booked trips.
- **Requirements** Default bookings to open on publication. Close bookings and set the cancellation cutoff five days before departure. Allow versioned club defaults, a late penalty percentage, date overrides agreed with the leader and a penalty override per trip or series. Explain when private questionnaire answers expire. Pin a revision and reserve a product before publication.
- **Acceptance** A seven-day trip keeps all seven dates. A time repeated by daylight saving requires an explicit offset.
- **Owner question** Leaders notify participants directly. Changes to booked dates and reservations still need a decision.

<a id="c2-012"></a>

### C2-012 · Committee planning and individual leaders

- **Area** Trips
- **Proposal** Initial release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** eventsAdmin
- **Dependencies** C2-011
- **Access** Event administrators plan dates. A committee contact grants no access to participant answers.
- **API review** Keep planning contacts separate from response committees. Check named leader eligibility for each trip.
- **Requirements** Advertise trips with dates, location, trip type and a named leader or planning group. Show volunteer offers to administrators for individual assignment.
- **Acceptance** Setting a committee cannot expose answers. Assign one eligible leader without changing another trip.
- **Owner question** A committee can advertise before a named leader is found. Booking publication currently requires a named leader.

<a id="c2-013"></a>

### C2-013 · Participant search and questionnaire entry

- **Area** Bookings
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** bookingPeopleView myBookingsView tm2BookingView
- **Mockup** Interactive
- **Screen** people
- **Dependencies** C2-001, C2-014
- **Access** Use the booking-scoped participant lookup and matching parent ownership checks.
- **API review** Check the booking-scoped search supports TM2 participants. Require bounded, privacy-filtered results and server validation of the selected ID.
- **Requirements** Debounce and cancel searches, separate IDs from display names, prevent duplicates and preserve the pinned questionnaire for each participant.
- **Acceptance** Typing after selection clears the stored ID. Replacing a participant requires new details and answers.
- **Owner question** Should frequent guests be saved, subject to permission?

<a id="c2-014"></a>

### C2-014 · Questionnaire libraries and revisions

- **Area** Trips
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** questionnaireView
- **Mockup** Partial
- **Screen** manage
- **Dependencies** C2-010
- **Access** questionnaires and tm2Questionnaires are separate capabilities. Administration uses the appropriate any scope.
- **API review** Map legacy and TM2 revisions independently. Verify editor actions, version conflicts and the references held by existing bookings.
- **Requirements** Keep legacy and TM2 revision histories separate. Publish immutable revisions, retire old definitions and detect conflicts.
- **Acceptance** Editing the library cannot change questions already pinned to a booking. A stale edit preserves local input.
- **Owner question** Which revision maintenance actions must be available in each editor?

<a id="c2-015"></a>

### C2-015 · Product catalogue and stock pools

- **Area** Equipment
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** tm2CatalogueView
- **Mockup** Partial
- **Screen** products
- **Dependencies** C2-010
- **Access** tm2Catalogue any GET and POST. Review unsupported edits separately.
- **API review** Reuse catalogue choices and creation. Review maintenance of existing products, pools and rates with active reservations.
- **Requirements** Manage products, pools, visibility, age variants and rates. Reserve event stock across variants. Existing product edits require contract review.
- **Acceptance** Two rate variants sharing one pool cannot consume the same last unit. Missing choices show a retry.
- **Owner question** What may change after stock has been reserved?

<a id="c2-016"></a>

### C2-016 · Booking checkout and payment status

- **Area** Finance
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** tm2BookingView bookingPaymentView
- **Mockup** Interactive
- **Screen** myPayments
- **Dependencies** C2-001, C2-003
- **Access** tm2Bookings own checkout. Legacy payments retain their own route and scope.
- **API review** Reuse per-booking checkout and reconciliation. Confirm status lookup for abandoned returns and pending attempts.
- **Requirements** Confirm free bookings directly. For paid trips show pending, declined and confirmed states and reconcile with the original attempt.
- **Acceptance** Retry after an interrupted checkout creates no second charge. A late provider confirmation updates the original booking.
- **Owner question** Which payment history should the first account screen show?

<a id="c2-017"></a>

### C2-017 · Membership offers, purchase and renewal

- **Area** Membership
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** tm2MembershipView
- **Mockup** Interactive
- **Screen** membership
- **Dependencies** C2-001, C2-019
- **Access** tm2MembershipOffers for eligible offers and checkout on the signed-in account.
- **API review** Reuse offers and individual purchases. Review the approval check before accepting a quote or extending paid coverage.
- **Requirements** Offer Apply for membership and Renew membership in My membership. Use the same age-based fee for both, prorate joins, quote the following period at full price and check confirmed cover at trip start.
- **Acceptance** A member whose coverage ends before departure sees the reason for the visitor rate. Verified payment extends coverage once.
- **Owner question** Should reminders be offered before launch?

<a id="c2-018"></a>

### C2-018 · Membership approval and trip prices

- **Area** Membership
- **Proposal** Initial release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** approvals
- **Dependencies** C2-010, C2-017
- **Access** Admin and SysAdmin policy controls are proposed. Confirm the underlying capability before implementation.
- **API review** Define approval records, policy read and update rights, eligibility dates and revalidation when the basket changes.
- **Requirements** Separate approval from the same-basket pricing switch. A pending request earns no discount. Preserve existing paid coverage.
- **Acceptance** A pending or declined request cannot earn a discount. With same-basket pricing off, purchasing a new term does not change the trip price in that transaction.
- **Owner question** Do approvals apply to every renewal or only new applications?

<a id="c2-019"></a>

### C2-019 · Membership cycles

- **Area** Membership
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** tm2CycleView
- **Mockup** Partial
- **Screen** approvals
- **Dependencies** C2-010
- **Access** tm2MembershipCycles any GET and POST.
- **API review** Reuse list and create. Keep existing cycle dates immutable.
- **Requirements** List and create non-overlapping coverage cycles. Treat existing dates as immutable while paid terms depend on them.
- **Acceptance** Reject an overlap and allow adjacent half-open cycles. Paid term history stays unchanged.
- **Owner question** How far in advance should administrators be able to create cycles?

<a id="c2-020"></a>

### C2-020 · Manual membership deposits

- **Area** Finance
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** tm2MembershipView
- **Mockup** Interactive
- **Screen** manual
- **Dependencies** C2-017
- **Access** tm2MembershipOffers for the member reference. tm2ManualMembershipPayments any GET and POST for recording.
- **API review** Reuse exact deposit references and manual settlement. Verify the approval boundary on this path too.
- **Requirements** Preserve the exact positive NZD fee below 50 cents. Match the amount, received date and unique deposit reference before granting coverage.
- **Acceptance** A 35-cent invoice rejects 34 cents, accepts 35 cents and rejects reusing the bank reference.
- **Owner question** Should this queue be visible to a custom treasurer grant?

<a id="c2-021"></a>

### C2-021 · Participant cancellation and refunds

- **Area** Bookings
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** tm2BookingView
- **Mockup** Interactive
- **Screen** cancel
- **Dependencies** C2-016
- **Access** tm2Bookings own cancellation under the booking lock.
- **API review** Reuse the per-person cancellation quote and confirmation. Verify pending refund visibility and duplicate submission handling.
- **Requirements** Show full, partial and zero refund cases. Recheck the penalty, release only the selected participant and preserve the original payment link.
- **Acceptance** Cancelling one traveller leaves others booked. Retrying does not issue a second refund.
- **Owner question** Which notices should be sent after cancellation?

<a id="c2-022"></a>

### C2-022 · Committee cancellation exceptions

- **Area** Bookings
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** tm2BookingView
- **Mockup** Gap
- **Screen** —
- **Dependencies** C2-021
- **Access** tm2CancellationExceptions plus the event committee restriction. No general administrator bypass.
- **API review** Reuse committee exception checks. Verify a restricted discovery path to the eligible booking and participant.
- **Requirements** After the start, use the full fee unless the committee records a lower negotiated fee, reason and actor.
- **Acceptance** An unrelated administrator is refused. The refund cannot exceed the original participant payment.
- **Owner question** Does the committee need a dedicated queue at launch?

<a id="c2-023"></a>

### C2-023 · Sensitive answers and disputes

- **Area** Operations
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** tm2ResponseView
- **Mockup** Partial
- **Screen** leader
- **Dependencies** C2-010, C2-014
- **Access** tm2EventResponses with assigned leader before the end and designated committee afterward. Dispute holds require the allowed write.
- **API review** Reuse time-bound response reads and dispute holds. Verify audit, retention and no-store behaviour.
- **Requirements** Audit reads, prevent caching, respect the six-month default and suspend expiry during disputes. Keep private answers out of general exports.
- **Acceptance** At event end leader access stops. A committee hold prevents deletion and closing it restores normal expiry.
- **Owner question** Who should receive notice when a dispute hold changes?

<a id="c2-024"></a>

### C2-024 · Profile and privacy

- **Area** Access
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** myProfileView
- **Mockup** Partial
- **Screen** profile
- **Dependencies** C2-001
- **Access** myProfile own read and update.
- **API review** Reuse own profile operations. Check version and privacy fields round-trip.
- **Requirements** Keep the member code read-only, preserve privacy consent and support a safe return after edit conflicts.
- **Acceptance** One account cannot open a different profile by changing the ID. A stale save preserves entered changes.
- **Owner question** Which fields may members edit without approval?

<a id="c2-025"></a>

### C2-025 · Public club pages

- **Area** Access
- **Proposal** Initial release
- **Priority** High
- **Client1** Improve
- **Sources** contentView
- **Mockup** Partial
- **Screen** public
- **Dependencies** C2-026
- **Access** Public Home, About and Contact only. Editing requires separately confirmed rights.
- **API review** Reuse public branding and club information. Confirm the source of any newly editable content.
- **Requirements** Retain public club information, sign-in entry, logo and a useful fallback when theme settings fail.
- **Acceptance** A signed-out visitor can find contact information without receiving any private member identity.
- **Owner question** Should club content be editable within Client2?

<a id="c2-026"></a>

### C2-026 · Club appearance and illustration library

- **Area** Experience
- **Proposal** Initial release
- **Priority** High
- **Client1** Improve
- **Sources** appearanceView
- **Mockup** Partial
- **Screen** appearance
- **Dependencies** C2-010
- **Access** siteAppearance any scope for publish and restore. Public readers receive only published settings.
- **API review** Reuse Appearance revisions, publication, restore and validation. Review any extra illustration fields.
- **Requirements** Preview brand colours and artwork, validate contrast, protect versions and preserve publication history and rollback.
- **Acceptance** Restore creates a new revision and preserves earlier publications. A missing image has a usable fallback.
- **Owner question** Which branding choices should be available to a club?

<a id="c2-027"></a>

### C2-027 · Account activation and user groups

- **Area** Access
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** userView userSecurityGroupView userAccountStatusView
- **Mockup** Interactive
- **Screen** admin
- **Dependencies** C2-010, C2-028
- **Access** users and securityUserGroup grants with group read access. Approval email requires users POST any.
- **API review** Reuse users, editor choices, approval email and versioned group membership writes.
- **Requirements** Keep membership edits under the selected user. Validate account status, unique username and group versions. Confirm approval email separately.
- **Acceptance** Removing the last active security manager fails safely. Cancelling an edit restores original groups.
- **Owner question** Should account activation and membership approval be separate queues?

<a id="c2-028"></a>

### C2-028 · Security policies and grants

- **Area** Access
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Carry
- **Sources** securityGroupView securityGroupResourceView resourceView accessLevelView accessScopeView
- **Mockup** Partial
- **Screen** system
- **Dependencies** C2-010
- **Access** securityGroup, securityGroupResource, securityResource, securityAccessLevel and securityAccessScope, restricted by action and scope.
- **API review** Reuse security group and grant operations. Verify last-administrator safeguards on every affected write.
- **Requirements** Edit grants within their parent groups. Preserve built-in identities and the last security administrator. Handle stale edits.
- **Acceptance** A renamed built-in group still works. A custom grant cannot act on records outside its scope.
- **Owner question** Which custom grant combinations should we verify at launch?

<a id="c2-029"></a>

### C2-029 · Account and trip reference lists

- **Area** Access
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** bookingStatusView seasonView tripDifficultyView tripStatusView tripTypeView userAgeGroupView userMemberStatusView
- **Mockup** Partial
- **Screen** system
- **Dependencies** C2-010
- **Access** Separate catalogue grants for bookingStatus, seasons, tripDifficulty, tripStatus, tripType, userAgeGroups and userMemberStatus.
- **API review** Reuse lookup routes and editor choices. Keep administrative grants separate from member-facing choices.
- **Requirements** Keep configuration separate from editor choices. Preserve stored zero values and non-overlapping age ranges.
- **Acceptance** A member can see their booking status without system catalogue access. Invalid age overlaps are rejected.
- **Owner question** Which lists are still shared with TM2?

<a id="c2-030"></a>

### C2-030 · Member home and my bookings

- **Area** Experience
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** mainView tm2BookingView
- **Mockup** Interactive
- **Screen** home
- **Dependencies** C2-001, C2-010
- **Access** Own bookings, membership and payment summaries only.
- **API review** Check bounded account summaries across both booking stores. Identify each record by source and ID before opening it.
- **Requirements** Prioritise upcoming dates, drafts, hire, payment reminders and announcements. Link every action to its record.
- **Acceptance** A pending payment is distinguished from a confirmed outing. An empty account gets a clear next step.
- **Owner question** Should upcoming trips or outstanding actions appear first?

<a id="c2-031"></a>

### C2-031 · Legacy trip administration and rosters

- **Area** Legacy
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** tripView bookingView bookingPeopleView tripParticipantStatusReport
- **Mockup** Partial
- **Screen** eventsAdmin
- **Dependencies** C2-010
- **Access** trips, bookings, bookingPeople and tripsReport with parent checks.
- **API review** Reuse legacy trip, booking and report routes for existing records. Confirm how future departures are routed at cutover.
- **Requirements** Provide legacy trip administration, nested booking management and authorised rosters in Client2. Preserve future departures and historic records.
- **Acceptance** Opening an old booking never resolves to a TM2 record with the same number.
- **Owner question** Should new trips use TM2 exclusively from cutover?

<a id="c2-032"></a>

### C2-032 · Legacy My Bookings

- **Area** Legacy
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** myBookingsView bookingPeopleView bookingPaymentView
- **Mockup** Partial
- **Screen** bookings
- **Dependencies** C2-031
- **Access** myBookings own scope, including paged trip and participant lookups.
- **API review** Reuse owned booking edits and paged choices. Keep the existing payment lock and questionnaire archive on trip changes.
- **Requirements** Open existing legacy bookings in Client2. Preserve draft continuation, trip changes, archived answers, separate filters and read-only paid history.
- **Acceptance** A paid booking stays locked after a full refund. A draft trip change archives answers and retains people.
- **Owner question** Should new bookings still be accepted on existing legacy trips?

<a id="c2-033"></a>

### C2-033 · Legacy prices and cost groups

- **Area** Legacy
- **Proposal** Initial release
- **Priority** Medium
- **Client1** Carry
- **Sources** tripCostGroupView tripCostView
- **Mockup** Partial
- **Screen** costGroups
- **Dependencies** C2-031
- **Access** tripCostGroups and tripCosts with parent filtering.
- **API review** Reuse legacy rates and group assignments. A shared-rate migration requires a separate parity check.
- **Requirements** Preserve legacy assignments, rate combinations and finalised prices. Compare quotes before moving to any shared model.
- **Acceptance** A historic quote remains reproducible after the current rate changes.
- **Owner question** When can the old rate editor be retired?

<a id="c2-034"></a>

### C2-034 · Legacy payments and refunds

- **Area** Legacy
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** paymentsView refundsView bookingPaymentView
- **Mockup** Partial
- **Screen** payments
- **Dependencies** C2-031
- **Access** payments and refunds grants, respecting ownership and immutable parent links.
- **API review** Reuse legacy finance commands. Preserve original payment and refund associations and distinguish provider-managed records.
- **Requirements** Keep manual entry, corrections, original references and refund history available. Separate provider-managed records.
- **Acceptance** An edit cannot move a payment to another booking or a refund to another payment.
- **Owner question** Which historic finance corrections must remain available to authorised staff?

<a id="c2-035"></a>

### C2-035 · Booking vouchers

- **Area** Legacy
- **Proposal** Initial release
- **Priority** Medium
- **Client1** Carry
- **Sources** bookingVoucherView
- **Mockup** Gap
- **Screen** —
- **Dependencies** C2-031
- **Access** bookingVouchers under the existing administration grants.
- **API review** Verify permitted voucher operations and outstanding references before changing issuance or redemption.
- **Requirements** Keep existing voucher administration and outstanding references accessible in Client2. Treat promotional codes as a separate proposal.
- **Acceptance** An outstanding voucher can be traced without silently converting it to a discount.
- **Owner question** Are vouchers still issued or needed only for history?

<a id="c2-036"></a>

### C2-036 · Gateway credentials and reconnect

- **Area** Access
- **Proposal** Initial release
- **Priority** High
- **Client1** Carry
- **Sources** gmailCertView
- **Mockup** Partial
- **Screen** gateways
- **Dependencies** C2-010
- **Access** gmailcert with existing any-scope PUT for reconnect.
- **API review** Reuse the restricted Gmail reconnect flow. Verify connection status exposes no credentials.
- **Requirements** Show connection health, recover from expired authorisation and never display secrets or OAuth codes.
- **Acceptance** A viewer without reconnect permission cannot start the exchange. Failure leaves the prior credential usable.
- **Owner question** Which gateway operations belong in the first system workspace?

<a id="c2-037"></a>

### C2-037 · Retired Group Booking

- **Area** Legacy
- **Proposal** Retired
- **Priority** Optional
- **Client1** Retired
- **Sources** —
- **Mockup** Gap
- **Screen** —
- **Dependencies** —
- **Access** No new route or grant. See migration 0041 and the architecture removal notes.
- **API review** No work. Preserve migration history and exclude retired actions from capability menus.
- **Requirements** Keep the retired resource out of Client2. Independent trip generation and adding several people are separate workflows.
- **Acceptance** No Group Booking action appears in menus or exports, even if an old grants list still names it.
- **Owner question** Confirm the historical label can stay in the migration record only.

<a id="c2-038"></a>

### C2-038 · Trip import and export

- **Area** Trips
- **Proposal** Initial release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** tripCSV
- **Dependencies** C2-006
- **Access** Export under any-scope tm2Events GET. Import also needs any-scope POST.
- **API review** Use format 1 with a 1 MiB file limit and up to 100 trips. Share the batch draft rules.
- **Requirements** Share a documented UTF-8 format, template and row preview. Reject malformed dates, duplicates and invalid references. Import as independent drafts.
- **Acceptance** Round-trip quoted commas and multiline descriptions. Invalid rows are skipped and participant or finance data never appears.
- **Owner question** Create only confirmed valid rows and report conflicts.

<a id="c2-039"></a>

### C2-039 · Readiness and lifecycle

- **Area** Trips
- **Proposal** Later release
- **Priority** High
- **Client1** Improve
- **Sources** tm2EventAdminView
- **Mockup** Interactive
- **Screen** lifecycle
- **Dependencies** C2-011, C2-012
- **Access** Event administration. Confirm permissions for lifecycle updates beyond publication.
- **API review** Review lifecycle state changes, readiness validation and concurrent edits after publication.
- **Requirements** Show planned, published, booking, completed and archived stages with leader, product, rate and minimum-number checks.
- **Acceptance** Prevent early publication with missing required items. Separate reminders from hard stops.
- **Owner question** Which minimum numbers or equipment checks should prevent departure?

<a id="c2-040"></a>

### C2-040 · Weather and road changes

- **Area** Operations
- **Proposal** Later release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** weather
- **Dependencies** C2-021, C2-039
- **Access** Designated event manager. Refund and communication authority are separate.
- **API review** Design preview and confirmation of changes to dates, reservations, payments and notifications.
- **Requirements** Preview provisional status, alternatives, postponement, movement and cancellation with participant impact and transfer offers.
- **Acceptance** A two-day trip retains both days after moving. Cancelling the preview leaves bookings and payments untouched.
- **Owner question** Who may make the weather call and approve compensation?

<a id="c2-041"></a>

### C2-041 · Bulk changes to existing trips

- **Area** Trips
- **Proposal** Later release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** bulk
- **Dependencies** C2-006, C2-038
- **Access** Check the required action for every selected trip, including export.
- **API review** Define per-trip version checks, result reporting and safe retries for selected updates.
- **Requirements** Review leader, price, capacity, publication, cancellation or next-year copies before applying a batch.
- **Acceptance** A conflicting trip is skipped and identified. A published price cannot be silently overwritten.
- **Owner question** Should any conflict block the whole batch?

<a id="c2-042"></a>

### C2-042 · Assigned leader workspace

- **Area** Operations
- **Proposal** Later release
- **Priority** High
- **Client1** Improve
- **Sources** tm2ResponseView tripParticipantStatusReport
- **Mockup** Interactive
- **Screen** leader
- **Dependencies** C2-023, C2-030
- **Access** Assigned leader on the event and appropriate roster grants.
- **API review** Verify assigned-event summaries and roster fields independently of access to questionnaire answers.
- **Requirements** Show attendance, contact options, report, allocated gear and time-bounded access to answers.
- **Acceptance** An unassigned leader cannot open the roster by guessing a URL. Printed attendance omits private answers.
- **Owner question** Which contact fields may appear on paper?

<a id="c2-043"></a>

### C2-043 · Safety, overdue returns and incidents

- **Area** Operations
- **Proposal** Later release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** field
- **Dependencies** C2-042
- **Access** Assigned leader and designated duty officer. Incident access needs review.
- **API review** Agree incident visibility, retention, escalation and overdue-return records before storing reports.
- **Requirements** Collect departure checks, expected return, headcount, return confirmation, near misses and overdue escalation.
- **Acceptance** A late trip remains visible until safe return. No alert is presented as delivered without acknowledgement.
- **Owner question** Who owns escalation and what happens without reception?

<a id="c2-044"></a>

### C2-044 · Equipment officer and stock calendar

- **Area** Equipment
- **Proposal** Later release
- **Priority** High
- **Client1** Improve
- **Sources** tm2CatalogueView tm2EventAdminView
- **Mockup** Interactive
- **Screen** gearOffice
- **Dependencies** C2-004, C2-015
- **Access** Catalogue and event availability rights. Officer actions require agreement.
- **API review** Check dated stock summaries. Review maintenance holds and officer allocation operations.
- **Requirements** Show direct hire and event allocations by date and distinguish unavailable items from maintenance.
- **Acceptance** An event allocation cannot displace a confirmed direct hire or live hold on the same dates.
- **Owner question** Which officers can reserve or release an event allocation?

<a id="c2-045"></a>

### C2-045 · Equipment desk and QR labels

- **Area** Equipment
- **Proposal** Longer term
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** desk
- **Dependencies** C2-044
- **Access** Authorised collection, return and maintenance staff.
- **API review** Design asset identifiers and collection, damage and return history. Recheck rights on every scan.
- **Requirements** Identify a sample asset by label or manual search. Track collection, overdue return, damage and return to service.
- **Acceptance** Reporting damage keeps the asset unavailable until a later inspection.
- **Owner question** Should stock be tracked by individual asset, quantity or both?

<a id="c2-046"></a>

### C2-046 · Treasurer and reconciliation

- **Area** Finance
- **Proposal** Later release
- **Priority** High
- **Client1** Improve
- **Sources** tm2MembershipView paymentsView refundsView
- **Mockup** Interactive
- **Screen** treasury
- **Dependencies** C2-016, C2-020, C2-034
- **Access** Finance and manual payment grants. A named workspace confers no additional rights.
- **API review** Check restricted reconciliation reads. Define an approval workflow before enabling adjustments.
- **Requirements** Review pending deposits and refunds, reconcile references and request an adjustment with a second approval.
- **Acceptance** An adjustment above the balance is rejected. No financial change occurs on request alone.
- **Owner question** Which adjustments require two different people?

<a id="c2-047"></a>

### C2-047 · Optional club features

- **Area** Operations
- **Proposal** Later release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** features
- **Dependencies** C2-010, C2-018
- **Access** Administrator configuration with an agreed capability. Separate switches from authorisation.
- **API review** Define validated settings, defaults and audit history. Keep existing records readable when a feature is disabled.
- **Requirements** Control hire, waiting lists, transport, family tools, instalments, codes, cards and incident reporting. Preserve history.
- **Acceptance** Turning a service off removes new entry points without granting or revoking a security group.
- **Owner question** Which services should be on for a new club?

<a id="c2-048"></a>

### C2-048 · Reports and insights

- **Area** Operations
- **Proposal** Later release
- **Priority** Medium
- **Client1** Improve
- **Sources** tripParticipantStatusReport
- **Mockup** Interactive
- **Screen** insights
- **Dependencies** C2-010, C2-030
- **Access** Scope each report and export to permitted records and fields.
- **API review** Check reporting filters, export permissions and row limits individually for each report.
- **Requirements** Report participation, membership, equipment, finance, leadership and safety. Save date filters, export and print.
- **Acceptance** A treasurer can export finance figures without seeing private incident details.
- **Owner question** Which reports are needed for committee meetings?

<a id="c2-049"></a>

### C2-049 · Announcements and communications

- **Area** Operations
- **Proposal** Later release
- **Priority** High
- **Client1** Improve
- **Sources** userView
- **Mockup** Interactive
- **Screen** communications
- **Dependencies** C2-010
- **Access** Existing approval emails have a separate grant. Bulk messaging needs audience rules.
- **API review** Review audience resolution, delivery rights and outbox deduplication for bulk messages.
- **Requirements** Draft targeted updates, show outbox state and retry failures. Keep an account approval distinct from a club announcement.
- **Acceptance** A leader can select only their participants. Retrying a message cannot notify the same recipients twice.
- **Owner question** Who may send to the entire club?

<a id="c2-050"></a>

### C2-050 · Notification centre and reminders

- **Area** Experience
- **Proposal** Later release
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** inbox
- **Dependencies** C2-030, C2-049
- **Access** Account-specific messages and preference controls.
- **API review** Define scoped notices, delivery preferences and reminder deduplication.
- **Requirements** Link deadlines, changes, hire returns and expiry reminders to the right record. Respect channel preferences.
- **Acceptance** A dismissed reminder cannot appear in the next signed-in account.
- **Owner question** Which safety and payment notices are mandatory?

<a id="c2-051"></a>

### C2-051 · Search, shortcuts and saved filters

- **Area** Experience
- **Proposal** Later release
- **Priority** Medium
- **Client1** Improve
- **Sources** tripParticipantStatusReport myBookingsView
- **Mockup** Interactive
- **Screen** finder
- **Dependencies** C2-010
- **Access** Search and recent results inherit access from the destination.
- **API review** Reuse scoped lookups where possible. Review cross-device storage for shortcuts and filters.
- **Requirements** Search permitted people, trips, equipment and booking references. Pin actions and restore filters with keyboard navigation.
- **Acceptance** A name visible to an administrator disappears when switching to a member without permission.
- **Owner question** Should saved filters follow the user between devices?

<a id="c2-052"></a>

### C2-052 · Audit and operational history

- **Area** Operations
- **Proposal** Later release
- **Priority** High
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** audit
- **Dependencies** C2-010, C2-023
- **Access** Administrative history and sensitive response access logs need distinct policies.
- **API review** Define bounded, redacted audit reads per resource and agree retention.
- **Requirements** Show action, actor, time and affected record without exposing credentials, private responses or payment secrets.
- **Acceptance** A change can be traced to its actor after a rename. General audit exports omit sensitive values.
- **Owner question** How long should normal administration activity be retained?

<a id="c2-053"></a>

### C2-053 · Accessible forms and recovery

- **Area** Experience
- **Proposal** Initial release
- **Priority** Essential
- **Client1** Improve
- **Sources** mainView utils
- **Mockup** Interactive
- **Screen** access
- **Dependencies** C2-001
- **Access** All visitors. Retry never extends the underlying authorisation.
- **API review** Verify structured errors, stale_record responses and retry semantics across all relevant handlers.
- **Requirements** Use labels, keyboard focus, status announcements, conflict recovery, loading and empty states, session expiry and unsaved-edit protection.
- **Acceptance** Complete a booking using a keyboard and a narrow viewport. A stale edit can be reviewed before discarding it.
- **Owner question** Which devices and assistive technologies should be included in acceptance testing?

<a id="c2-054"></a>

### C2-054 · Flexible booking and payment options

- **Area** Finance
- **Proposal** Longer term
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** flex
- **Dependencies** C2-016, C2-021, C2-046
- **Access** Purchaser and separate adjustment approver. No assumed ledger changes.
- **API review** Agree financial rules and ledger effects before extending quote, settlement and refund commands.
- **Requirements** Explore deposits, instalments, expiry, credits, promotion codes, transfers and substitutions. Recheck prices and collect new answers.
- **Acceptance** A partial payment reduces only the correct balance. A transfer preview shows the difference and requires confirmation.
- **Owner question** What are the deposit, refund and credit expiry rules?

<a id="c2-055"></a>

### C2-055 · Households and family profiles

- **Area** Membership
- **Proposal** Longer term
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** family
- **Dependencies** C2-013, C2-017
- **Access** Consent and authority to act on behalf of each participant must be established.
- **API review** Define authority, consent, revocation and record visibility for each relationship.
- **Requirements** Manage household relationships, saved people, next category and age transitions without assuming guardianship.
- **Acceptance** A child moving age bands is quoted for the event date. Removing a link preserves past bookings.
- **Owner question** Who can manage a dependent profile?

<a id="c2-056"></a>

### C2-056 · Maps and GPX

- **Area** Experience
- **Proposal** Longer term
- **Priority** Optional
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** journey
- **Dependencies** C2-002
- **Access** Visible trip information only. Location privacy requires review.
- **API review** Review authorised route files, format validation and location privacy.
- **Requirements** Provide route context and a downloadable track with source and safety guidance. Current routes are illustrative.
- **Acceptance** The sample file is clearly marked fictional and works without an external mapping provider.
- **Owner question** Who is responsible for approving the route?

<a id="c2-057"></a>

### C2-057 · Personal preferences and installation

- **Area** Experience
- **Proposal** Longer term
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** prefs
- **Dependencies** C2-010, C2-053
- **Access** Own preferences only. Sensitive material requires a separate offline review.
- **API review** Review storage for synchronised preferences. Keep installation independent of sensitive data caching.
- **Requirements** Choose density, theme, starting view and notification settings. Show an installation preview and safe offline recovery.
- **Acceptance** Account switching restores defaults. A lost connection never makes private answers available from cache.
- **Owner question** Which read-only information is appropriate offline?

<a id="c2-058"></a>

### C2-058 · Waiting lists and promotion

- **Area** Bookings
- **Proposal** Later release
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Partial
- **Screen** trips
- **Dependencies** C2-003, C2-050
- **Access** Eligible participant and event manager under separate actions.
- **API review** Define queue ordering, expiring offers and atomic capacity claims on promotion.
- **Requirements** Join or leave a full trip, explain position and alert a member when a place becomes available.
- **Acceptance** Two people cannot accept the same final place. A cancelled request no longer receives offers.
- **Owner question** Is promotion automatic or subject to leader review?

<a id="c2-059"></a>

### C2-059 · Activity illustrations and branding assets

- **Area** Experience
- **Proposal** Longer term
- **Priority** Medium
- **Client1** New
- **Sources** —
- **Mockup** Interactive
- **Screen** library
- **Dependencies** C2-026
- **Access** Members browse. Authorised editors assign club artwork.
- **API review** Use local assets where possible. Check whether Appearance needs new assignment fields.
- **Requirements** Offer original tramping, skiing, cycling, kayaking and climbing art with safe fallback text and crop rules.
- **Acceptance** A missing banner leaves the title and dates legible in light and dark mode.
- **Owner question** Which activities need new artwork first?

<a id="c2-060"></a>

### C2-060 · Offline access and device loss

- **Area** Operations
- **Proposal** Longer term
- **Priority** Optional
- **Client1** New
- **Sources** —
- **Mockup** Partial
- **Screen** access
- **Dependencies** C2-023, C2-043, C2-053
- **Access** No sensitive offline access is authorised. Keep no-store protection for response data.
- **API review** Review data classifications, expiry and revocation before any offline persistence. Exclude private answers.
- **Requirements** Define offline boundaries, expiry, account changes and lost-device recovery before considering local storage.
- **Acceptance** An offline test cannot reveal another account’s answers or report successful synchronisation prematurely.
- **Owner question** Is an offline feature needed at all, and can it use only public information?
