-- Earlier versions of notes, so a change can be looked up and undone.
CREATE TABLE note_versions (
  id       INTEGER PRIMARY KEY,
  note_id  INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  title    TEXT    NOT NULL,
  content  TEXT    NOT NULL,
  saved_at INTEGER NOT NULL -- when this version was written
);

CREATE INDEX note_versions_note ON note_versions(note_id, saved_at);
