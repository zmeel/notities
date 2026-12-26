-- The notes that belong to an appointment. An appointment is known by its
-- UID, which it keeps when it moves to another time or calendar. There is no
-- reference to calendar_events: the note stays when the appointment goes.
CREATE TABLE event_notes (
  note_id  INTEGER PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
  uid      TEXT    NOT NULL,
  day      TEXT    NOT NULL, -- of a series: the day this time was planned on, such as "2026-12-28"
  title    TEXT    NOT NULL, -- the name and start when the note was made
  start_at INTEGER NOT NULL
);
