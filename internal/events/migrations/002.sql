ALTER TABLE events ADD COLUMN kind TEXT NOT NULL DEFAULT 'event' CHECK (kind IN ('event', 'competition'));

CREATE TABLE teams (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id INTEGER NOT NULL REFERENCES events(id),
    captain_id TEXT NOT NULL,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    score INTEGER CHECK (score BETWEEN 0 AND 1000000),
    UNIQUE (event_id, captain_id),
    UNIQUE (event_id, name_key)
);
CREATE INDEX team_captain ON teams (captain_id);
