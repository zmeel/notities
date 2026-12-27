-- Indexes for the lists on the home page, the tasks and the photos. SQLite
-- only uses one when a query has the same condition, letter for letter.
-- notes_recent has no column "archived": with it, SQLite would also take this
-- index to count the notes per topic, and every page would get slower.
CREATE INDEX notes_recent ON notes(updated_at DESC, id DESC) WHERE archived = 0;
CREATE INDEX notes_pinned ON notes(archived, updated_at DESC, id DESC) WHERE pinned = 1;
CREATE INDEX notes_open_tasks ON notes(archived, updated_at DESC, id DESC) WHERE instr(content, '[ ]') > 0;
CREATE INDEX notes_with_photos ON notes(archived, updated_at DESC, id DESC) WHERE instr(content, '](/photos/') > 0;

-- The full-text indexes again, now with an index on the first one, two and
-- three letters: searching while someone types starts with those. The
-- triggers belong to notes and file_pages, so they stay.
DROP TABLE notes_fts;
CREATE VIRTUAL TABLE notes_fts USING fts5(
  title, content,
  content = 'notes', content_rowid = 'id',
  tokenize = 'unicode61 remove_diacritics 2', prefix = '1 2 3'
);
INSERT INTO notes_fts(notes_fts) VALUES ('rebuild');

DROP TABLE file_pages_fts;
CREATE VIRTUAL TABLE file_pages_fts USING fts5(
  text,
  content = 'file_pages', content_rowid = 'id',
  tokenize = 'unicode61 remove_diacritics 2', prefix = '1 2 3'
);
INSERT INTO file_pages_fts(file_pages_fts) VALUES ('rebuild');
