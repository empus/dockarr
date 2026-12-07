-- Master schema for SQLite: the complete, current schema.
--
-- New installations load this file directly and are then marked as being at
-- the latest migration. Existing installations run migrations/ instead.
-- Every migration MUST be reflected here; TestSchemaMatchesMigrations fails
-- if the two drift apart. sqlc also generates query code from this file.

CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    username      TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    password_hash TEXT    NOT NULL,
    role          TEXT    NOT NULL DEFAULT 'admin',
    created_at    INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE sessions (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);

CREATE INDEX sessions_expires ON sessions (expires_at);

-- WebAuthn credentials. credential holds the engine-neutral JSON record the
-- auth package produces; id is the credential ID the authenticator returns.
CREATE TABLE passkeys (
    id           BLOB    PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    credential   BLOB    NOT NULL,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    last_used_at INTEGER
);

CREATE INDEX passkeys_user ON passkeys (user_id);

-- Key/value configuration (stack services, global options). Secret values are
-- sealed with the key in $DOCKARR_CONFIG_DIR/secret.key before they get here.
CREATE TABLE settings (
    key        TEXT    PRIMARY KEY,
    value      TEXT    NOT NULL,
    secret     BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- How full the data share was, one row per day (days since 1970-01-01 UTC),
-- updated through the day, for the Storage page's history and forecast.
CREATE TABLE share_usage (
    day   INTEGER PRIMARY KEY,
    used  INTEGER NOT NULL,
    total INTEGER NOT NULL
);
