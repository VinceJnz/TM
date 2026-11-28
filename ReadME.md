# Trip Manager

Trip Manager is a web application for organizations that schedule trips, manage participant bookings, and collect payments. Members can find trips by month, type, and difficulty, then create and resume draft bookings, add participants, and complete any required questionnaires. My Bookings brings together drafts, upcoming trips, and past bookings.

Trip administrators manage the schedule, trip costs, reusable questionnaires, and participant rosters. Authorized staff can manage vouchers, payments, and refunds. System administrators manage accounts and access through group membership and grants. Each grant defines a resource, an HTTP method, and whether access covers a member's own records or all records.

## How it works

The Go server serves the web app and its HTTP API. The browser client is written in Go and compiled to WebAssembly with Go or TinyGo. PostgreSQL stores trips, bookings, accounts, permissions, and financial records. The application supports sign-in with an emailed one-time code, a password followed by an emailed code, or Google OAuth. Gmail handles application email, and Stripe handles online checkout and supported refunds.

## Repository layout

| Path | Contents |
| --- | --- |
| [`api-server/`](api-server/) | Go HTTP API, application services, SQL stores, and provider integrations |
| [`client1/`](client1/) | Go WebAssembly client, browser views, and API adapter |
| [`api-server/static/`](api-server/static/) | Browser entry points and styles served by the API |
| [`api-server/migrations/`](api-server/migrations/) | Embedded, ordered PostgreSQL migrations |
| [`scripts/`](scripts/) | Release verification and installation scripts |

`api-server/` and `client1/` are separate Go modules. The default API image builds the browser client from source and packages it with the server. [Architecture](ARCHITECTURE.md) describes the component boundaries and project decisions. [Development instructions](AGENTS.md) cover repository conventions and verification.

## Setup and verification

For a new PostgreSQL database, follow the [fresh installation guide](docs/fresh-install.md) to initialize the schema and bootstrap a verified system administrator. The [release operations guide](docs/release-operations.md) covers image builds, runtime configuration, and deployment.

Run the release checks from the repository root in PowerShell with Docker and dependency access:

```powershell
./scripts/verify-release.ps1
```

The script builds both WebAssembly variants and checks the API, PostgreSQL integration, and packaged application, including browser booking autocomplete and synthetic sign-in.
