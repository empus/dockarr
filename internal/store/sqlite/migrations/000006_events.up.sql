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
