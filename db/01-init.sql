-- The database is created automatically from the POSTGRES_DB environment variable (see .env).
https://www.google.com/-- All scripts in /docker-entrypoint-initdb.d/ are executed inside that database.

CREATE TABLE IF NOT EXISTS users (
    id UUID NOT NULL PRIMARY KEY DEFAULT gen_random_uuid (),
    name VARCHAR(100),
    email VARCHAR(254) UNIQUE NOT NULL,
    hashed_password TEXT, -- NULL for users who sign in only with Google
    google_sub TEXT UNIQUE, -- Google's permanent user ID ("sub"); NULL if Google isn't linked
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    last_login TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Login sessions. Only the SHA-256 of the token is stored, never the token itself.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT NOT NULL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS Note (
    id UUID NOT NULL PRIMARY KEY DEFAULT gen_random_uuid (),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS Vocabulary (
    id UUID NOT NULL PRIMARY KEY DEFAULT gen_random_uuid (),
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    word TEXT,
    example_sentences TEXT,
    comment TEXT,
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    CHECK (
        num_nonnulls (
            word,
            example_sentences,
            comment
        ) >= 1
    )
);