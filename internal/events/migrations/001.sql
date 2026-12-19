CREATE TABLE guild (
    id TEXT PRIMARY KEY
);
CREATE TABLE events (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    starts_at INTEGER NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity BETWEEN 1 AND 5000),
    cancelled INTEGER NOT NULL DEFAULT 0 CHECK (cancelled IN (0, 1))
);
CREATE TABLE registrations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id INTEGER NOT NULL REFERENCES events(id),
    user_id TEXT NOT NULL,
    confirmed INTEGER NOT NULL CHECK (confirmed IN (0, 1)),
    reminder INTEGER NOT NULL DEFAULT 0 CHECK (reminder IN (0, 1)),
    reminder_attempted INTEGER NOT NULL DEFAULT 0 CHECK (reminder_attempted IN (0, 1)),
    UNIQUE (event_id, user_id)
);
CREATE INDEX registration_queue ON registrations (event_id, confirmed, id);
CREATE INDEX registration_user ON registrations (user_id);
CREATE INDEX events_upcoming ON events (cancelled, starts_at);
CREATE TABLE feedback (
    event_id INTEGER NOT NULL REFERENCES events(id),
    user_id TEXT NOT NULL,
    rating INTEGER NOT NULL CHECK (rating BETWEEN 1 AND 5),
    PRIMARY KEY (event_id, user_id)
);
