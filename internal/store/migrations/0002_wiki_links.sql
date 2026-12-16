-- Wiki links: every note gets a normalised title to link to, and
-- note_links records which titles a note links to, for "links to this note".
ALTER TABLE notes ADD COLUMN title_key TEXT NOT NULL DEFAULT '';

CREATE INDEX notes_title_key ON notes(title_key);

CREATE TABLE note_links (
  note_id    INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  target_key TEXT    NOT NULL,
  PRIMARY KEY (note_id, target_key)
) WITHOUT ROWID;

CREATE INDEX note_links_target ON note_links(target_key);
