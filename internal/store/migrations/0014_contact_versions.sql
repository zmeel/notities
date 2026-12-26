-- How a contact was on the server just before Notities changed or deleted
-- it, so that can be undone. These do have the photo, unlike contacts.vcard.
CREATE TABLE contact_versions (
  id       INTEGER PRIMARY KEY,
  note_id  INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  vcard    TEXT    NOT NULL,
  saved_at INTEGER NOT NULL
);

CREATE INDEX contact_versions_note ON contact_versions(note_id, id);
