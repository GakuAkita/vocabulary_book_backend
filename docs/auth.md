# Authentication

## Overview

- Passwords are hashed with **bcrypt**.
- Signing in creates a **session**: the client gets a random token, and the database stores only its **SHA-256 hash**. If the database leaks, the hashes can't be used to sign in.
- The client stores only the token and sends it as `Authorization: Bearer <token>`.
- The server finds the `user_id` from the token. The client never sends a `user_id`.
- Sessions last **30 days** and use **sliding expiry**: each authenticated request moves the expiry to 30 days from now.
- Each sign-in creates a new session, so every device has its own token.

## Rate limits

| Limit     | Applies to                    | Allowance                           |
|-----------|-------------------------------|-------------------------------------|
| Per IP    | `/signup`, `/signin`, `/me`   | 5 at once, then 1 every 12 seconds  |
| Per email | `/signin`                     | 10 at once, then 1 every 6 minutes  |

## Sign up sequence

Sign-up only creates the user. It doesn't return a token, so the client signs in afterwards.

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server
    participant DB as Postgres

    C->>S: POST /signup {email, password}
    S->>S: validate body, email format,<br/>password length (8-72)
    alt invalid input
        S-->>C: 400 Bad Request
    else valid
        S->>S: normalize email (trim + lowercase)
        S->>S: bcrypt hash password
        S->>DB: INSERT user (email, hashed_password)
        alt email already exists (UNIQUE constraint)
            DB-->>S: unique violation
            S-->>C: 409 Email already registered
        else inserted
            DB-->>S: user
            S-->>C: 201 {id, email, created_at}
        end
    end
```

## Sign in and authenticated request sequence

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server
    participant DB as Postgres

    Note over C,DB: Sign in
    C->>S: POST /signin {email, password}
    S->>DB: SELECT user WHERE email = ?
    DB-->>S: user (hashed_password)
    S->>S: bcrypt compare password
    alt wrong email or password
        S-->>C: 401 Invalid email or password
    else correct
        S->>S: generate token, hash = SHA-256(token)
        S->>DB: INSERT session (hash, user_id, now + 30d)
        S-->>C: 200 {token, expires_at}
        C->>C: store token
    end

    Note over C,DB: Authenticated request (/me)
    C->>S: GET /me<br/>Authorization: Bearer <token>
    S->>S: hash = SHA-256(token)
    S->>DB: UPDATE sessions SET expires_at = now + 30d<br/>WHERE token_hash = hash AND expires_at > now()<br/>RETURNING user_id
    alt session valid
        DB-->>S: user_id
        S->>DB: SELECT user WHERE id = user_id
        DB-->>S: user
        S-->>C: 200 {id, email, created_at}
    else expired or unknown token
        DB-->>S: no row
        S-->>C: 401 Unauthorized
        C->>C: delete token, show login
    end
```

## Client rules

1. After sign-in, store the token.
2. Send `Authorization: Bearer <token>` on every authenticated request.
3. On `401`, delete the token and show the login screen.

The client doesn't need to track the expiry date. The server decides whether a token is still valid.
