-- Attachments: the files themselves live in the data folder, named after
-- the SHA-256 of their content; this table says which note they belong to.
CREATE TABLE attachments (
  id         INTEGER PRIMARY KEY,
  note_id    INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  filename   TEXT    NOT NULL,
  mime_type  TEXT    NOT NULL,
  size       INTEGER NOT NULL,
  sha256     TEXT    NOT NULL,
  source     TEXT    NOT NULL DEFAULT '',
  source_id  TEXT    NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);

CREATE INDEX attachments_note ON attachments(note_id);
CREATE UNIQUE INDEX attachments_source ON attachments(source, source_id) WHERE source <> '';
