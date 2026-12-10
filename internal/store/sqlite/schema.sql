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

-- IRC bots (internal/chat). config is the bot's settings as JSON, owned by
-- the chat package; secrets is a JSON object of values sealed with secret.key.
CREATE TABLE chat_bots (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    config     TEXT    NOT NULL,
    secrets    TEXT    NOT NULL DEFAULT '{}',
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- A bot's users: who they are on its network, their role and Seerr user, as
-- JSON in data. Handles are unique per bot.
CREATE TABLE chat_users (
    id     INTEGER PRIMARY KEY,
    bot_id INTEGER NOT NULL REFERENCES chat_bots (id) ON DELETE CASCADE,
    handle TEXT    NOT NULL COLLATE NOCASE,
    data   TEXT    NOT NULL,
    UNIQUE (bot_id, handle)
);

-- Commands that changed something, per bot; the newest 1000 are kept.
CREATE TABLE chat_audit (
    id      INTEGER PRIMARY KEY,
    bot_id  INTEGER NOT NULL REFERENCES chat_bots (id) ON DELETE CASCADE,
    at      INTEGER NOT NULL,
    who     TEXT    NOT NULL,
    command TEXT    NOT NULL,
    result  TEXT    NOT NULL
);

CREATE INDEX chat_audit_bot ON chat_audit (bot_id, id);

CREATE TABLE events (
    id      INTEGER PRIMARY KEY,
    at      INTEGER NOT NULL,
    app     TEXT    NOT NULL,
    kind    TEXT    NOT NULL,
    source  TEXT    NOT NULL,
    message TEXT    NOT NULL,
    actor   TEXT    NOT NULL DEFAULT '',
    count   INTEGER NOT NULL DEFAULT 1,
    open    BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX events_at ON events (at);
CREATE INDEX events_open ON events (source, open);

CREATE TABLE event_seen (
    user_id INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    seen_id INTEGER NOT NULL
);
