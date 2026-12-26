-- How an appointment was on the server just before Notities changed or
-- deleted it, so that can be undone. Not tied to calendar_events: a deleted
-- appointment is no longer there.
CREATE TABLE calendar_versions (
  id       INTEGER PRIMARY KEY,
  calendar TEXT    NOT NULL,           -- the address of the calendar on the server
  href     TEXT    NOT NULL,           -- the address of the appointment
  ics      TEXT    NOT NULL,           -- with attachments, unlike calendar_events
  deleted  INTEGER NOT NULL DEFAULT 0, -- 1: Notities deleted it after this
  saved_at INTEGER NOT NULL
);
