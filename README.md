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

## Run the Go binary directly

Point `EXPTRACK_GO_DATABASE_URL` at a dedicated PostgreSQL database. Use `sslmode=verify-full` for a remote database. Go also accepts the standard PostgreSQL connection environment variables when `PGHOST` is set. The Go schema is independent of the old Java database; start with an empty database.

Cookies are Secure by default. Set `EXPTRACK_SESSION_COOKIE_SECURE=false` only for local HTTP testing.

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
