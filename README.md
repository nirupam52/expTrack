# ExpTrack

## Run the app

Install Docker Desktop, then run:

```sh
docker compose up --build
```

Open http://localhost:8080. Go initializes the PostgreSQL schema on first start. Data persists in Docker's `go-postgres-data` volume.

The default database name, user, and password are `exptrack`. To use other values, set the `EXPTRACK_DATABASE_NAME`, `EXPTRACK_DATABASE_USERNAME`, and `EXPTRACK_DATABASE_PASSWORD` environment variables before you start the stack.

To reset to an empty database, stop the stack and remove its volumes:

```sh
docker compose down --volumes
```

## Upgrade from Spring Boot

Back up the old `postgres-data` volume before you start Go. Go uses a separate `go-postgres-data` volume. It starts with no accounts or expenses from Spring Boot. The Java comparison stack also uses a separate volume.

To reopen the old ledger, stop the Go stack with `docker compose stop`. Then run `docker compose up --build` from your previous Spring Boot release. Use the original Compose project name (`-p <project>`) and database settings so Compose reuses `postgres-data`. Keep both volumes. Do not use `docker compose down --volumes` during the switch.

## Run the Go binary directly

Point `EXPTRACK_GO_DATABASE_URL` at a dedicated PostgreSQL database. Use `sslmode=verify-full` for a remote database. Go also accepts the standard PostgreSQL connection environment variables when `PGHOST` is set. The Go schema is independent of the old Java database; start with an empty database.

Cookies are Secure by default. Set `EXPTRACK_SESSION_COOKIE_SECURE=false` only for local HTTP testing.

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

## Verify the app

Install Node 24, Docker Compose, and `curl`. Set up the frontend tests once:

```sh
npm --prefix frontend ci
(cd frontend && npx playwright install chromium)
```

On Linux, use `npx playwright install --with-deps chromium` if Chromium needs system libraries.

Run the same live Go checks as CI from the repository root:

```sh
bash scripts/verify.sh
```

The runner checks the packaged app, runs the Go tests, and runs the Chromium contract against disposable PostgreSQL. It prints stack logs on failure and removes its own containers and data.

For focused frontend checks, run `npm --prefix frontend test` or `npm --prefix frontend run test:browser`. The browser suite uses mock API responses and does not need Docker.

Run `bash scripts/verify.sh java` to check the Spring Boot baseline against a separate fresh database. This compares behavior, not data migration.
