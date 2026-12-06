CREATE TABLE settings (
    key        TEXT    PRIMARY KEY,
    value      TEXT    NOT NULL,
    secret     BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
