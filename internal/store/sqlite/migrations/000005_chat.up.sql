CREATE TABLE chat_bots (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    config     TEXT    NOT NULL,
    secrets    TEXT    NOT NULL DEFAULT '{}',
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE chat_users (
    id     INTEGER PRIMARY KEY,
    bot_id INTEGER NOT NULL REFERENCES chat_bots (id) ON DELETE CASCADE,
    handle TEXT    NOT NULL COLLATE NOCASE,
    data   TEXT    NOT NULL,
    UNIQUE (bot_id, handle)
);

CREATE TABLE chat_audit (
    id      INTEGER PRIMARY KEY,
    bot_id  INTEGER NOT NULL REFERENCES chat_bots (id) ON DELETE CASCADE,
    at      INTEGER NOT NULL,
    who     TEXT    NOT NULL,
    command TEXT    NOT NULL,
    result  TEXT    NOT NULL
);

CREATE INDEX chat_audit_bot ON chat_audit (bot_id, id);
