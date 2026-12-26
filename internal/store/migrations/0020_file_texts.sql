-- The text of attachments, to search in. It belongs to the content of a file,
-- so the same file with two notes is read once. A file that was read but has
-- no text, such as a scan, has a row in file_texts and no pages.
CREATE TABLE file_texts (
  sha256  TEXT    PRIMARY KEY,
  read_at INTEGER NOT NULL
);

CREATE TABLE file_pages (
  id     INTEGER PRIMARY KEY,
  sha256 TEXT    NOT NULL REFERENCES file_texts(sha256) ON DELETE CASCADE,
  number INTEGER NOT NULL, -- 0 in a file without pages
  text   TEXT    NOT NULL
);

CREATE INDEX file_pages_file ON file_pages(sha256);

-- Full-text index over the pages, kept in sync by the triggers below.
CREATE VIRTUAL TABLE file_pages_fts USING fts5(
  text,
  content = 'file_pages', content_rowid = 'id',
  tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER file_pages_fts_insert AFTER INSERT ON file_pages BEGIN
  INSERT INTO file_pages_fts(rowid, text) VALUES (new.id, new.text);
END;

CREATE TRIGGER file_pages_fts_delete AFTER DELETE ON file_pages BEGIN
  INSERT INTO file_pages_fts(file_pages_fts, rowid, text) VALUES ('delete', old.id, old.text);
END;

-- Full-text index over the names of attachments.
CREATE VIRTUAL TABLE attachments_fts USING fts5(
  filename,
  content = 'attachments', content_rowid = 'id',
  tokenize = 'unicode61 remove_diacritics 2'
);

INSERT INTO attachments_fts(attachments_fts) VALUES ('rebuild');

CREATE TRIGGER attachments_fts_insert AFTER INSERT ON attachments BEGIN
  INSERT INTO attachments_fts(rowid, filename) VALUES (new.id, new.filename);
END;

CREATE TRIGGER attachments_fts_delete AFTER DELETE ON attachments BEGIN
  INSERT INTO attachments_fts(attachments_fts, rowid, filename) VALUES ('delete', old.id, old.filename);
END;

CREATE TRIGGER attachments_fts_update AFTER UPDATE OF filename ON attachments BEGIN
  INSERT INTO attachments_fts(attachments_fts, rowid, filename) VALUES ('delete', old.id, old.filename);
  INSERT INTO attachments_fts(rowid, filename) VALUES (new.id, new.filename);
END;
