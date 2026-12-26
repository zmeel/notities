-- A copy of the calendars on a CalDAV server such as Synology Calendar. The
-- server is the source; this copy is replaced whenever it changes there.
CREATE TABLE calendars (
  id    INTEGER PRIMARY KEY,
  href  TEXT NOT NULL UNIQUE,     -- the address on the server
  name  TEXT NOT NULL,
  color TEXT NOT NULL DEFAULT ''  -- such as "#2f5bd3"
);

CREATE TABLE calendar_events (
  id          INTEGER PRIMARY KEY,
  calendar_id INTEGER NOT NULL REFERENCES calendars(id) ON DELETE CASCADE,
  href        TEXT    NOT NULL UNIQUE,
  etag        TEXT    NOT NULL,            -- changes with every change there
  ics         TEXT    NOT NULL,            -- without attachments
  search      TEXT    NOT NULL DEFAULT '', -- title, place and description
  first_at    INTEGER NOT NULL,            -- start of the first time
  last_at     INTEGER                      -- end of the last time; NULL: it goes on
);

CREATE INDEX calendar_events_calendar ON calendar_events(calendar_id);
CREATE INDEX calendar_events_first ON calendar_events(first_at);

-- Full-text index over the appointments, kept in sync by the triggers below.
CREATE VIRTUAL TABLE calendar_fts USING fts5(
  search,
  content = 'calendar_events', content_rowid = 'id',
  tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER calendar_fts_insert AFTER INSERT ON calendar_events BEGIN
  INSERT INTO calendar_fts(rowid, search) VALUES (new.id, new.search);
END;

CREATE TRIGGER calendar_fts_delete AFTER DELETE ON calendar_events BEGIN
  INSERT INTO calendar_fts(calendar_fts, rowid, search) VALUES ('delete', old.id, old.search);
END;

CREATE TRIGGER calendar_fts_update AFTER UPDATE OF search ON calendar_events BEGIN
  INSERT INTO calendar_fts(calendar_fts, rowid, search) VALUES ('delete', old.id, old.search);
  INSERT INTO calendar_fts(rowid, search) VALUES (new.id, new.search);
END;

-- Notes of kind 'month': the title is the month, the content is what the
-- user writes. The appointments are not in here.
CREATE TABLE calendar_months (
  note_id INTEGER PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
  month   TEXT    NOT NULL UNIQUE          -- such as "2026-12"
);
