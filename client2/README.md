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

For an existing local Compose development setup, include `-f docker-compose.client2.yml` after the usual Compose files. Rebuild the API image for the Go route changes. The overlay mounts the local build read-only at `/app/client2-dist`. The default release image still targets Client1. Use the [database cutover guide](../docs/client2/DATABASE.md) to apply migrations through 0088, refresh database runtime privileges and verify the matching API before startup.

The shell reads `/client-config.js`, `/site-brand.js`, `/site-theme.css` and the optional published logo. Client2 uses the configured API path, host-only session and server grants. The server authorises each operation. Signing out, losing a session or switching accounts clears the query cache. The existing Google return URL controls which client receives the popup. A test environment configured to return to Client2 should use its HTTPS `/client2/` URL.

## Current development scope

- Sign in with email codes or password plus code, request a password reset, open the existing Google flow, and sign out. Verify the database session before showing private data.
- Browse open TM2 events, search by name or description, filter by event-local month, and open details in another tab.
- Save TM2 event drafts for yourself, another visible account or guests. The server supplies eligible rates, booking dates, questionnaire revision and the quote. The end date on the booking form is exclusive.
- **Previous records** provides paginated, read-only access to original trips, bookings, payments and refunds according to existing GET permissions. **My bookings** and **Manage trips** also show the corresponding original records. Expand a booking to see the recorded price, date warnings and permitted participant, payment and refund details. Archived experiment records stay offline.
- View personal TM2 bookings and create direct hire drafts. A draft does not reserve inventory, confirm attendance or collect payment.
- **Fees and stock** at `/client2/admin/fees` shows original trip schedules to accounts with both trip pricing read grants, and catalogue pricing and stock to catalogue readers. All three grants require any scope. This is a read-only review page.
- Under **Manage trips**, accounts with any-scope `tm2Events` GET can review trip details, booking windows and product reservations. Creating drafts, reserving products and publishing also require any-scope POST.
- **Create trip** supports single-day and multi-day trips. Select an eligible named leader and a committee, then enter dates in the trip's time zone. If the clock repeats an hour, select which offset applies. The server validates membership on the trip start date.
- **Set up trip** reserves a product across the trip dates, with the selected variants available for booking. A required product and a questionnaire revision are needed for publication. If the draft has changed, review your selections before confirming a reload.

This is an initial implementation. Registration, legacy record edits, editing existing trips, committee-only planning, batch creation, CSV exchange, payments, membership approvals, system administration and production packaging remain open. Stripe currently returns to a Client1 route. Agree the checkout and return flow before connecting it. Use the [feature register](../docs/client2/FEATURES.md) and [replacement plan](../docs/client2/ROADMAP.md) to review the remaining work.
