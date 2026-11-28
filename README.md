# VocabBackend

Go HTTP API with PostgreSQL for the Vocab app. Runs with Docker Compose on a PC for development and on a Raspberry Pi in production.

## Layout

```
backend/   Go source (cmd/server = entry point, internal/ = handlers, models, repositories)
db/        Postgres init scripts (run only when postgres-data/ is empty)
scripts/   Maintenance scripts (Postgres update with backup)
docs/      Design notes and diagrams
```

## Setup

1. Install Docker Desktop.
2. Copy `.env.example` to `.env` and set real passwords. `dev.bat` does this for you on the first run.

## Development (Windows)

```
dev          Start db, then build and run backend
dev down     Stop containers (data in postgres-data\ is kept)
dev logs     Follow logs
dev psql     Open a psql shell as the admin user
```

The API is available at `http://localhost:18080`. From the Android emulator, use `http://10.0.2.2:18080`.

## Production (Raspberry Pi)

```
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

To update Postgres to the newest minor version (takes a backup first):

```
bash scripts/update-postgres.sh
```

## API

| Method | Path      | Auth         | Description                          |
|--------|-----------|--------------|--------------------------------------|
| POST   | `/signup` | -            | Create a user with email + password  |
| POST   | `/signin` | -            | Sign in and get a session token      |
| GET    | `/me`     | Bearer token | Get the signed-in user               |

See [docs/auth.md](docs/auth.md) for how authentication works.
