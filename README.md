# ExpTrack

## Run the app

Install Docker Desktop, then run:

```sh
docker compose up --build
```

Open http://localhost:8080. Go initializes PostgreSQL on first start. Data persists in Docker's `go-postgres-data` volume.

The default database name, user, and password are `exptrack`. To use other values, set the `EXPTRACK_DATABASE_NAME`, `EXPTRACK_DATABASE_USERNAME`, and `EXPTRACK_DATABASE_PASSWORD` environment variables before you start the stack.

To reset to an empty database, stop the stack and remove its volumes:

```sh
docker compose down --volumes
```

## Run the Go binary directly

Point `EXPTRACK_GO_DATABASE_URL` at a dedicated PostgreSQL database. Use `sslmode=verify-full` for a remote database. Go also accepts the standard PostgreSQL connection environment variables when `PGHOST` is set.

Cookies are Secure by default. Set `EXPTRACK_SESSION_COOKIE_SECURE=false` only for local HTTP testing.

Run one app process per deployment. Sessions are stored in that process. They end after 30 minutes without activity or when the process restarts.

For HTTPS access, use a reverse proxy. To apply sign-in and registration limits per client, set `EXPTRACK_TRUSTED_PROXY_CIDRS` to the proxy's source addresses as seen by Go. Use comma-separated CIDRs, for example `192.0.2.10/32,2001:db8::10/128`.

The directly connected proxy must replace `X-Real-IP` with one verified client IP address. Do not let other clients connect from a trusted address. Without this setting, Go ignores forwarded addresses and uses the connection IP.

To export the Linux binary:

```sh
docker build --target go-binary --output type=local,dest=./dist .
```

`dist/exptrack` includes the frontend and listens on port 8080. `dist/exptrack healthcheck` probes the running server.

To build and run without Docker, install Go 1.27.5 and Node 24. Run these commands from the repository root:

```sh
mkdir -p dist
(cd backend/go && go build -o ../../dist/exptrack ./cmd/exptrack)
npm --prefix frontend ci
npm --prefix frontend run build
./dist/exptrack
```

This build reads the frontend from `frontend/build`, relative to the working directory. To run it from another directory or use a different frontend build, set `EXPTRACK_WEB_DIR` to the directory that contains the built `index.html`.

## Develop

```sh
docker compose -f compose.yaml -f compose.debug.yaml up --watch
```

Open http://localhost:5173 for the Svelte dev server. The Go API is at http://localhost:8080. PostgreSQL is reachable at `127.0.0.1:5432`.

## Verify the app

For fast Go checks, install Go 1.27.5 and a C compiler for the race detector. These checks do not need Docker, PostgreSQL, Node, or frontend build files:

```sh
cd backend/go
gofmt -l .
go mod tidy -diff
go vet -tags=integration ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -tags=integration -checks='SA*,S*,ST1005,U1000' ./...
go test -race ./...
```

`gofmt -l .` lists any files that need formatting.

For live checks, install Node 24, Docker Compose, and `curl`. Set up the frontend tests once:

```sh
npm --prefix frontend ci
(cd frontend && npx playwright install chromium)
```

On Linux, use `npx playwright install --with-deps chromium` if Chromium needs system libraries.

Run the same live Go checks as CI from the repository root:

```sh
bash scripts/verify.sh
```

The runner checks the packaged app and runs tagged Go REST and schema tests and the Chromium contract against disposable PostgreSQL. It sets `EXPTRACK_TEST_URL` and `EXPTRACK_TEST_DATABASE_URL` for the Go tests. It prints stack logs on failure and removes its own containers and data.

For focused frontend checks, run `npm --prefix frontend test` or `npm --prefix frontend run test:browser`. The browser suite uses mock API responses and does not need Docker.
