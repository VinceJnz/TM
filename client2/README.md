# Trip Manager Client2

Client2 is a Vue 3 application in development on `codex/client2`. Open **/client2/** on the same HTTPS host as the Go API. The [interactive mockup](mockups/index.html) is a separate design reference with fictional data.

## Build and verify

Use Node.js 22.18 or later in the Node 22 line with npm. From `client2/`, run the following commands.

```sh
npm ci
npm test
npm run build
npm run test:browser
```

The build runs the TypeScript checks, bundles the application and writes third-party notices. Vite replaces the contents of the dedicated `api-server/client2-dist/` directory. Keep this directory for generated files only. Node is a build tool. Browser assets include the Material Icons font, alpine illustration and the notices at `/client2/THIRD-PARTY-NOTICES.txt`.

The browser test uses the built files with intercepted requests and synthetic fixtures. It runs headless Microsoft Edge by default. Set `BROWSER_CHANNEL=chrome` to use installed Chrome. It never needs a database or account credentials. Run `go test ./...` from `api-server/` for the separate API checks.

## Local development

Run the updated Go server from `api-server/` with the existing development configuration and a disposable database. Use the club's test inbox. The server reads the built files on request, so rebuild after UI changes. Visiting the HTML file directly bypasses the API configuration and secure session cookie.

For an existing local Compose development setup, include `-f docker-compose.client2.yml` after the usual Compose files. Rebuild the API image for the Go route changes. The overlay mounts the local build read-only at `/app/client2-dist`. The default release image still targets Client1. Use the [database cutover guide](../docs/client2/DATABASE.md) to apply migrations through 0095, refresh database runtime privileges and verify the matching API before startup.

The shell reads `/client-config.js`, `/site-brand.js`, `/site-theme.css` and the optional published logo. Client2 uses the configured API path, host-only session and server grants. The server authorises each operation. Signing out, losing a session or switching accounts clears the query cache. The existing Google return URL controls which client receives the popup. A test environment configured to return to Client2 should use its HTTPS `/client2/` URL.

## Current development scope

- Sign in with email codes or password plus code, request a password reset, open the existing Google flow, and sign out. Verify the database session before showing private data.
- Browse open TM2 events, search by name or description, filter by event-local month, and open details in another tab.
- Save TM2 event drafts for yourself, another visible account or guests. The server supplies eligible rates, booking dates, questionnaire revision and the quote. The end date on the booking form is exclusive.
- **Previous records** provides paginated, read-only access to original trips, bookings, payments and refunds according to existing GET permissions. **My bookings** and **Manage trips** also show the corresponding original records. Expand a booking to see the recorded price, date warnings and permitted participant, payment and refund details. Archived experiment records stay offline.
- View personal TM2 bookings and create direct hire drafts. A draft does not reserve inventory, confirm attendance or collect payment.
- **Fees and stock** at `/client2/admin/fees` shows original trip schedules to accounts with both trip pricing read grants, and catalogue pricing and stock to catalogue readers. All three grants require any scope. This is a read-only review page.
- Under **Manage trips**, accounts with any-scope `tm2Events` GET can review trip details, booking windows and product reservations. Creating drafts, reserving products and publishing also require any-scope POST.

## Trip planning

1. Open **Manage trips** at `/client2/admin/events`. Use the calendar or list to review dates, filter by status or find trips that need a leader. You can copy an existing trip into a new draft.
2. Use **Create trip** to enter a single-day or multi-day trip, a planning group or named leader, and the committee responsible for post-trip answers. A planning group gets no access to answers. Enter local times in the trip zone and choose an offset if a clock hour repeats. An optional participant limit applies across all product variants.
3. To create a series, open `/client2/admin/events/series`. Set the first start and finish, choose the repeat period and enter a total trip count including the first departure. You can also set an end date. Review the dates and deselect unwanted rows. Confirmed valid rows become independent drafts. Assigning a leader, reserving products or cancelling one has no effect on the others.
4. **Advertise trip** puts a future trip with dates, location and trip type on the member schedule. Members can volunteer on trips seeking a leader. Review volunteers and edit the individual trip to assign an eligible member.
5. For booking publication, assign an active leader with membership on the start date, reserve a required dated product with eligible variants and choose a published questionnaire revision. The booking window must still be valid. If a concurrent edit intervenes, review the form before confirming a reload.

### Booking policy

Open **Manage trips → Booking policy** to change club defaults for new trips. Bookings open on publication by default. Both the booking deadline and cancellation cutoff are five calendar days before the local departure time. Use **Adjust dates** on the trip to set an exception agreed with the leader. Set **Default late penalty (%)** for cancellations after the cutoff and before departure. It starts at 0%. Use **Adjust penalty** on a trip or series to enter a different rate or **Use club default** to restore it. Saved trips retain their dates and rates. The privacy setting controls when private questionnaire answers become eligible for deletion after a trip. Open disputes pause deletion.

### CSV exchange

Download the template from `/client2/admin/events/import` or export selected or filtered trips. Preserve the header, format number 1, UTF-8 encoding and column order. Use `publication` in `booking_opens_at` for an opening at publication. Use numeric reference IDs from this installation, local ISO dates and times with an explicit offset for ambiguous hours, and basis points for penalties (100 equals 1%). Quote commas and line breaks and double embedded quotes. Import up to 100 rows and 1 MiB at once. Only trip settings travel with the file. Reservations, participant data, payments and publication state stay behind.

Review skipped rows, correct conflicts in the input and preview again. A retry checks the original name and departure as well as the current schedule. Import creates drafts and never updates existing trips.

### Booked trips

Open **Trip updates** at `/client2/trip-updates`. The assigned leader can replace the description and send the change immediately. Booking owners and linked participants receive in-app notices until the trip ends. Owners pass changes on to guests. Recipients can accept or request withdrawal. The leader sees the names for follow-up. Requests leave bookings, payments and refunds unchanged. Dates, reservations and other trip settings are locked once bookings exist.

## Memberships

Open **Memberships** at `/client2/admin/memberships`. The available sections follow the signed-in account's grants.

1. In **Cycles**, enter the first and last days of cover. Dates are inclusive on screen. The API stores the day after the last day as its exclusive boundary. Include today in the first cycle. Add the immediately following cycle to enable advance renewal.
2. In **Membership fees**, publish a product with a unique stock code and a full NZD fee per rate. Choose age groups and optional visibility groups. The same fee applies when joining or renewing. Review the amounts before publishing. Cycle dates and published fees cannot be edited here.
3. Open **My membership** at `/client2/membership` and choose **Apply for membership** or **Renew membership**. The account needs a birth date matching a configured rate. The club can approve or decline an application under **Approvals**. Another reviewer must decide your own application. A decline requires a message visible to the applicant.
4. Refresh **My membership** after review. Select the current quote for the approved cycle. Free terms confirm immediately. Below NZ$0.50 the club matches an exact bank transfer under **Deposits**. Larger payments use Stripe. On return, refresh to see verified payment status.
5. **Trip pricing** saves the future combined checkout rule. Separate purchases still use confirmed coverage at the local start of the trip.

## Accounts and system administration

Email and Google signup ask for date of birth. **My profile** and **System administration → Users** show the current age group below the date. Changing a date updates the preview immediately. A missing range or failed lookup leaves the form usable. Configure ranges in **Configuration → Age groups**. A range of `[18,65)` includes the 18th birthday and ends on the 65th birthday. Leave the range empty for categories that age alone cannot determine.

The API calculates the applicable age group for the date a trip, hire or membership starts. A participant can therefore qualify for a different rate on a future trip.

Open **System administration** in the navigation drawer or account menu. The dashboard and each route check the current session's resource, HTTP method and scope. The server remains responsible for every permission and ownership check.

| Route under `/client2/` | Purpose | Read access |
|---|---|---|
| `profile` | View or update personal details, privacy, email verification and password recovery | myProfile own |
| `system/users` | Search and page through users, create and edit accounts, change account status, request approval email, manage group membership | users any |
| `system/groups` | Edit group definitions and their resource grants | securityGroup any |
| `system/lists` | Account, age, trip, resource and access definitions | Each catalogue's any-scope grant |
| `system/appearance` | Preview colours and artwork, publish, restore the previous revision or use defaults | siteAppearance any |
| `system/email` | Check integration status, refresh or reconnect Gmail and replace credentials | gmailcert any |
| `system/audit` | Page through security changes by time, user ID, action and record | securityAudit any |
| `system/operations` | Check queues, failures, connections and integration availability | operations any |

Use the sign-in page to register by email or continue Google registration. Verification leaves new accounts awaiting activation. A member can request a password reset for an existing password. Verified email changes require the myProfile POST grant. Account activation is separate from membership approval.

User listings request 25 records per page. Name and username search uses the server's bounded lookup after two characters. Opening a row loads the selected account and choices. Group memberships use securityUserGroup and securityGroup read permissions. Grant definitions use securityGroupResource and the three security lookup permissions. Each write requires the matching method. Changes to account status, username or email require a reason and revoke the affected account's sessions. Sending the approval email requires a separate confirmation.

Edit conflicts preserve the form. Client2 sends the displayed version on security removals. The API checks it in the write transaction and protects the last active security administrator. Migration 0089 grants SysAdmin read access to security audit and diagnostics. The security audit omits raw actor strings, private record contents and request IDs.

## Remaining work

Legacy record edits, booking checkout, combined payments, changes to booked dates and production packaging remain open. Use the [feature register](../docs/client2/FEATURES.md) and [replacement plan](../docs/client2/ROADMAP.md) to review the remaining work.
