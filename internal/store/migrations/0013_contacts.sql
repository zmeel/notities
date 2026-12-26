-- Contacts from a CardDAV server such as Synology Contacts. Each contact is
-- a note of kind 'contact': the title is the name, the content is what the
-- user writes. The details below come from the server and are replaced
-- whenever the contact changes there.
CREATE TABLE contacts (
  note_id INTEGER PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
  href    TEXT    NOT NULL UNIQUE,     -- the address on the server
  etag    TEXT    NOT NULL,            -- changes with every change there
  vcard   TEXT    NOT NULL,            -- without photos
  org     TEXT    NOT NULL DEFAULT '', -- for the list of contacts
  phone   TEXT    NOT NULL DEFAULT '',
  search  TEXT    NOT NULL DEFAULT '', -- all details as text
  numbers TEXT    NOT NULL DEFAULT '', -- phone numbers as digits only
  gone    INTEGER NOT NULL DEFAULT 0   -- 1: no longer on the server
);

-- Full-text index over the details, kept in sync by the triggers below.
CREATE VIRTUAL TABLE contacts_fts USING fts5(
  search, numbers,
  content = 'contacts', content_rowid = 'note_id',
  tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER contacts_fts_insert AFTER INSERT ON contacts BEGIN
  INSERT INTO contacts_fts(rowid, search, numbers) VALUES (new.note_id, new.search, new.numbers);
END;

CREATE TRIGGER contacts_fts_delete AFTER DELETE ON contacts BEGIN
  INSERT INTO contacts_fts(contacts_fts, rowid, search, numbers)
  VALUES ('delete', old.note_id, old.search, old.numbers);
END;

CREATE TRIGGER contacts_fts_update AFTER UPDATE OF search, numbers ON contacts BEGIN
  INSERT INTO contacts_fts(contacts_fts, rowid, search, numbers)
  VALUES ('delete', old.note_id, old.search, old.numbers);
  INSERT INTO contacts_fts(rowid, search, numbers) VALUES (new.note_id, new.search, new.numbers);
END;
