# Fresh PostgreSQL installation

1. Provision an empty database, a migration owner, and a separate API runtime login. Follow the role and connection settings in [Runtime database permissions](runtime-database-permissions.md).
2. Run the candidate release's `tm-migrate -fresh-baseline -grant-role <runtime-role>` with the migration owner's credentials. This installs the consolidated schema and initial grants. Use the runtime credentials to run `tm-migrate -check-runtime`.
3. Start the same API release and check readiness. Register the designated administrator using the normal signup flow and verify the email address. The account should be awaiting activation.
4. Connect as the database's migration owner with `psql`. Pass the exact verified account username and use the same connection settings as the migration command.

   ```powershell
   psql -X -v username=installation-admin -f scripts/bootstrap-sysadmin.sql
   ```

   The script activates the verified account and adds it to the group identified by the `sysadmin` system key. It refuses to run while an active SysAdmin member exists. Signup and sign-in use the configured authentication provider.
5. Repeat `tm-migrate -check-runtime` using the runtime credentials. Confirm the active SysAdmin flag is true and the required grants are verified. Sign in to Client2 and open **System administration → System health → Permission integrity**. On a fresh install, the differences from the [published defaults](permission-policy.csv) should all be zero. Verify Users and Security groups, then test Admin and member accounts against the expected capabilities, including the trip editor and Booking Status.

If no active SysAdmin member remains, the installation owner can run the same script for a newly verified account. If a SysAdmin member remains active but effective permissions were lost, restore the required grants from the installation's approved grant policy in a reviewed migration-owner transaction. Verify sign-in and the security management actions afterward.

The consolidated snapshot includes changes through 0039. Only use `scripts/seed-install-grants.sql` when reproducing that historical snapshot. The fresh installer applies later migrations and resolves the current permission templates using immutable keys. It creates no user or password. Initial startup allows registration before a SysAdmin has been assigned.

Existing installations use the standard migration command. It preserves customised grants and reports differences. Once the first active SysAdmin exists, assign and verify a replacement before deactivating that account or removing it from the group. A missing required grant stops a deployment. Resolve the discrepancy with the installation owner before retrying.
