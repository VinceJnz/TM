# Client2 replacement plan

30 December 2026 · [Feature register](FEATURES.md) · [Interactive catalogue](../../client2/mockups/trip-manager.html#start=roadmap&role=sysadmin) · [Design reference](DESIGN.md)

## Confirmed direction

Client2 replaces Client1. Deliver the Vue application, the Go API changes it needs and their release checks together on `codex/client2`. Preserve the earlier Client1 and API versions on `codex/project-improvements`. The old build remains a development reference. A user must be able to complete every supported task without opening Client1 after cutover.

Keep existing sessions, ownership checks and capability-based permissions. Discuss concrete changes to API contracts, authentication or grants with the owner before implementation. Approval of the replacement strategy does not decide the details of those changes.

The agreed visual direction uses the alpine theme, a collapsible side menu, separate member and administration layouts, a shared header and account menu. The design includes full trip details in a separate tab, equipment hire, payment, group editing, guest selection, variable trip lengths, independent trips generated in batches and CSV exchange. Membership requires approval. An administrator or system administrator can control same-transaction member pricing. A pending application cannot qualify someone for a discount.

## Database consolidation

The [single-schema cutover](DATABASE.md) preserves the original and TM2 records. [Phase 3](DATABASE.md#phase-3) maps original records into read-only history in My bookings and Manage trips. Previous records retains paginated access to the original lists. Participant, payment and refund details use existing permissions. **Fees and stock** displays the shared fee register through existing pricing and catalogue permissions. Legacy edits, finance workflows and new bookings on legacy departures remain separate release decisions.

## Phase 4 administration

The [Client2 administration screens](../../client2/README.md#accounts-and-system-administration) reuse the existing authentication, profile, account, security, catalogue, appearance, email and operations APIs. The dashboard is assembled from current grants. Keep the approval email separate from account activation and from membership purchases.

The approved Phase 4 API changes add a bounded security audit list, transactional version checks for security removals and any-scope GET grants for SysAdmin on securityAudit and operations. The audit omits stored snapshots, raw actor details, private responses and financial information. See [administration cutover](DATABASE.md#phase-4).

## Phase 5 membership

[Membership management](../../client2/README.md#memberships) covers applications, decisions, membership offers and checkout, cycles, fees and manual deposits. Each join or renewal currently needs its own cycle approval. The [0090 migration](DATABASE.md#phase-5) preserves existing purchases. The same-payment pricing setting defaults off. Applying it to a basket remains part of combined checkout.

## Phase 6 trip management

[Trip planning](../../client2/README.md#trip-planning) covers the calendar, single and multi-day trips, independent series, CSV exchange, planning groups, advertisements and volunteer offers. The assigned leader can send operational changes directly to booked accounts. A withdrawal request needs club follow-up. The [0091 and 0092 migrations](DATABASE.md#phase-6) keep existing bookings and financial records intact.

## Proposed scope for review

| Stage | Count | Recommendation |
|---|---:|---|
| Initial release | 36 | Cover current work in Client2 including legacy records, TM2, member services, financial operations and system administration. Include combined checkout, approval and pricing policy, multi-day trips, committee planning, draft generation and CSV. |
| Later release | 14 | Extend existing operations with readiness checks, weather changes, bulk updates, specialist workspaces, reports, communications, audit views, waiting lists and saved searches. |
| Longer term | 9 | Explore transport, digital cards, asset scanning, flexible payments, households, maps, preferences, additional artwork and offline use. |
| Retired | 1 | Group Booking was removed in migration 0041. Keep its history and exclude its obsolete actions. |

The [register](FEATURES.md#index) maps all 40 top-level [Client1 view directories](../../client1/views/) to at least one initial proposal. A view reference identifies where to inspect behaviour. It cannot establish that every operation has been reproduced. The mockup has 38 interactive examples and 19 partial examples. The two active gaps are [committee cancellation exceptions](FEATURES.md#c2-022) and [vouchers](FEATURES.md#c2-035). The third gap is the retired feature. No production workflow has been signed off.

A later improvement must leave today's operation usable at launch. For example, the enhanced treasurer workspace may follow later while recording deposits and processing existing refunds remain launch requirements. The same distinction applies to leader access to answers, stock reservations, reports and approval emails.

## Decisions to review first

| Area | Recommended starting position | Decision still needed |
|---|---|---|
| [Legacy bookings](FEATURES.md#c2-032) | Use TM2 for newly created trips. Keep existing legacy trips, drafts, approved edits, payments, refunds and vouchers accessible under their current rules in Client2. Identify a record by its source and ID. | Can members make **new bookings on an existing legacy departure** until it closes? Verify outstanding vouchers and future departures before retiring any operation. |
| [Combined payment](FEATURES.md#c2-005) | Include one basket and one provider payment for eligible items. Allow removal of a pending membership without losing other items. Keep the club pricing switch off initially. | Confirm whether to wait for approval or allow payment for the other items immediately. Review the per-cycle approval rule and how manual deposits interact with a basket. |
| [Trip planning](FEATURES.md#c2-012) | Advertise with a planning group or a named leader once dates, location and type are set. Assign an eligible leader before opening bookings. | Review the process for changing booked dates or reservations. |
| [CSV and series](FEATURES.md#c2-038) | Preview proposed dates, skipped rows and conflicts. Create valid drafts only after confirmation. Make retry safe per row. | Create only confirmed valid rows and report conflicts. |

These are proposals. The approval switch shown in the mockup explores automatic approvals. Keep approval required for implementation unless the owner explicitly chooses otherwise. The pricing switch is independent.

## API review for the replacement

Use the [current contract notes](../api-contracts.md), [registered handlers](../../api-server/localHandlers/) and the **API review** field of each feature. Check behaviour against the code and controlled fixtures before agreeing the revised contract.

| Work | Existing starting point | Work to review on the Client2 branch |
|---|---|---|
| Identity and access | [Session and permissions](../../ARCHITECTURE.md#client2-web-application), users and security group grants | Check signup, recovery, logout, session expiry, scoped menus and group versions. Map workspaces to existing grants before proposing any additions. |
| Events and inventory | [Events](../../api-server/localHandlers/handlerTM2Events/handler.go) support listing, choices, draft creation, reservations and publishing. [Catalogue](../../api-server/localHandlers/handlerTM2Catalogue/) supports choices and creation. | Trip planning supports individual leader changes and checks reservations when draft dates move. Review inventory administration and the remaining booked-trip changes. |
| Booking and hire | [TM2 bookings](../../api-server/localHandlers/handlerTM2Bookings/) provide offers, drafts and per-booking checkout. | Check discovery outside booking windows, bounded person search, guest eligibility and individual questionnaire revisions. Recheck quotes and availability at checkout. |
| Membership and money | [Cycles and membership](../../api-server/localHandlers/handlerTM2Cycles/) and booking checkout use separate attempts. | One basket requires a server quote, line allocations and a single retry-safe settlement design. Cover policy changes, expiry, conflicting stock, manual amounts, refunds and verified provider callbacks. |
| Legacy and TM2 records | Distinct booking, questionnaire and payment histories | Preserve existing references and ownership. Avoid implicit conversion, duplicate charges or rewriting paid records. Any proposed migration needs a reviewed data mapping and reconciliation checks. |
| Governance | Existing user management, finance, Appearance, credentials, committee exceptions and response access | Exercise restricted actions with real grants. Check stale edits, audit, retention, disputes and redaction. Confirm exported trip columns exclude participants, private answers and finance. |

## Review procedure

1. Open [the preview](../../client2/mockups/index.html) locally and choose **Feature catalogue** under **Start screen**. Review the four decisions above, then filter by release, area or Client1 disposition. Search by ID, operation or capability.
2. Compare the requirements, source screens, access, API work and acceptance check. Open the related example where available. Use **Discuss** for unresolved questions and record the reason. Set a priority and use **Save and next**.
3. Check dependency conflicts after moving a feature. Resolve any earlier feature that depends on later work. Check the two active mockup gaps explicitly.
4. Download **review JSON** before closing or reloading. Import it to resume. CSV is for comparing proposals with decisions. Both exports contain working notes and must use fictional data.
5. Record agreed scope in this document and update the register. Run `./scripts/sync-client2-register.ps1` and then `./scripts/sync-client2-register.ps1 -Check`. The mockup cannot change repository files.

## Release checks before switching clients

- Trace every supported Client1 operation to an accepted Client2 path or an explicit retirement decision. Include existing records, privileged actions and failure recovery. Resolve all required API gaps in the same release.
- Test the matched application and API on disposable data. Include other users' records, scoped custom grants, expiry, price changes, concurrent stock claims, duplicate callbacks, pending payments and partial refunds.
- Verify any migrations on both fresh and upgraded disposable databases. Reconcile identifiers, totals, stock and historical access. Document compatibility, backup, rollback and recovery for the matched versions before deployment.
- Build and test the packaged Vue assets with the API, configured prefix, same-origin cookies, public branding and direct route refreshes. Exercise the critical journeys with WASM absent. Run the [responsive and keyboard checks](DESIGN.md#review-checklist) separately from the existing Client1 release checks.
- Agree the cutover window and acceptance evidence with the owner. Preserving the old branch alone does not establish database rollback compatibility. No deployment or data change is part of the design review.
