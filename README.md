# ExpTrack

## Run the app

Install Docker Desktop, then run:

```sh
docker compose up --build
```

Open http://localhost:8080. Data persists in Docker's `postgres-data` volume.

The default database name, user, and password are `exptrack`. To use other values, set the `EXPTRACK_DATABASE_NAME`, `EXPTRACK_DATABASE_USERNAME`, and `EXPTRACK_DATABASE_PASSWORD` environment variables before you start the stack.

To reset to an empty database, stop the stack and remove its volumes:

```sh
docker compose down --volumes
```

## Preview the Go build

Use a test PostgreSQL database with the existing Flyway migrations already applied. Go does not run migrations.

Set `EXPTRACK_GO_DATABASE_URL` to a PostgreSQL URL (`postgresql://…`) reachable from the preview container. Use `sslmode=verify-full` for a remote database.

For local HTTP only, disable the secure cookie flag when you start the preview:

```sh
docker build --target go-preview -t exptrack-go-preview .
docker run --rm -p 127.0.0.1:18080:8080 \
  -e EXPTRACK_GO_DATABASE_URL -e EXPTRACK_SESSION_COOKIE_SECURE=false exptrack-go-preview
```

Open http://localhost:18080. Sign in to add, edit, search, and delete expenses or view the dashboard.
Use the standard Compose stack to change your password or default currency.

To export the Linux binary instead, use:

```sh
docker build --target go-binary --output type=local,dest=./dist .
```

`dist/exptrack` includes the frontend and listens on port 8080. It uses the same environment variables.

## Develop

```sh
docker compose -f compose.yaml -f compose.debug.yaml up --watch
```

Open http://localhost:5173 for the Svelte dev server. The Spring Boot API remains at http://localhost:8080, and PostgreSQL is reachable at `127.0.0.1:5432` for direct inspection.
