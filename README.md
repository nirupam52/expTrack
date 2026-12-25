# ExpTrack

## Run the app

Install Docker Desktop, then run:

```sh
docker compose up --build
```

Open http://localhost:8080. Go initializes the PostgreSQL schema on first start. Data persists in Docker's `postgres-data` volume.

The default database name, user, and password are `exptrack`. To use other values, set the `EXPTRACK_DATABASE_NAME`, `EXPTRACK_DATABASE_USERNAME`, and `EXPTRACK_DATABASE_PASSWORD` environment variables before you start the stack.

To reset to an empty database, stop the stack and remove its volumes:

```sh
docker compose down --volumes
```

## Upgrade from Spring Boot

Stop the Spring Boot app and back up its PostgreSQL database before you start Go.
Keep the same Compose project name, database volume, and database settings.
Do not run `docker compose down --volumes`.

Go upgrades the database on first start. Accounts, passwords, preferences, and expenses carry over.
Users sign in again with their existing passwords.

To roll back, stop Go and restore the pre-upgrade backup before starting Spring Boot.
Spring Boot cannot use the upgraded database. The backup does not contain changes made after the upgrade.

To test the upgrade with disposable data, install the frontend test dependencies and run `bash scripts/verify-upgrade.sh`.

## Run the Go binary directly

Point `EXPTRACK_GO_DATABASE_URL` at a dedicated PostgreSQL database. Use `sslmode=verify-full` for a remote database. Go also accepts the standard PostgreSQL connection environment variables when `PGHOST` is set.

Cookies are Secure by default. Set `EXPTRACK_SESSION_COOKIE_SECURE=false` only for local HTTP testing.

For an existing Spring Boot database, stop the old app and make a backup before you point Go at it.
Do not run both apps against that database.

For HTTPS access, use a reverse proxy. To apply sign-in and registration limits per client, set `EXPTRACK_TRUSTED_PROXY_CIDRS` to the proxy's source addresses as seen by Go. Use comma-separated CIDRs, for example `192.0.2.10/32,2001:db8::10/128`.

The directly connected proxy must replace `X-Real-IP` with one verified client IP address. Do not let other clients connect from a trusted address. Without this setting, Go ignores forwarded addresses and uses the connection IP.

To export the Linux binary:

```sh
docker build --target go-binary --output type=local,dest=./dist .
```

`dist/exptrack` includes the frontend and listens on port 8080. `dist/exptrack healthcheck` probes the running server.

## Develop

```sh
docker compose -f compose.yaml -f compose.debug.yaml up --watch
```

Open http://localhost:5173 for the Svelte dev server. The Go API is at http://localhost:8080. PostgreSQL is reachable at `127.0.0.1:5432`.

## Verify the Java and Go behavior contract

Run the same Chromium scenarios against separate databases. The Java stack is only a reference for comparison, not a prerequisite for Go.

```sh
EXPTRACK_HTTP_PORT=18080 EXPTRACK_SESSION_COOKIE_SECURE=false \
  docker compose -p exptrack-go-contract up --build --wait
EXPTRACK_HTTP_PORT=18081 EXPTRACK_SESSION_COOKIE_SECURE=false \
  docker compose -p exptrack-java-contract -f compose.yaml -f compose.java-baseline.yaml up --build --wait
cd frontend
npm ci
npx playwright install chromium
CONTRACT_BASE_URL=http://127.0.0.1:18081 npm run test:contract
CONTRACT_BASE_URL=http://127.0.0.1:18080 npm run test:contract
```

To stop the reference stacks, use `docker compose down` with the same project names and Compose files.
