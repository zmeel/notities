-- Topics form a tree: parent_id NULL means a top-level topic.
CREATE TABLE topics (
  id          INTEGER PRIMARY KEY,
  parent_id   INTEGER REFERENCES topics(id),
  name        TEXT    NOT NULL,
  description TEXT    NOT NULL DEFAULT '',
  position    INTEGER NOT NULL DEFAULT 0,
  created_at  INTEGER NOT NULL,
  updated_at  INTEGER NOT NULL
);

CREATE INDEX topics_parent ON topics(parent_id);

-- Notes without a topic (topic_id NULL) are "unsorted".
CREATE TABLE notes (
  id         INTEGER PRIMARY KEY,
  topic_id   INTEGER REFERENCES topics(id),
  title      TEXT    NOT NULL DEFAULT '',
  content    TEXT    NOT NULL DEFAULT '',
  pinned     INTEGER NOT NULL DEFAULT 0,
  archived   INTEGER NOT NULL DEFAULT 0,
  source     TEXT    NOT NULL DEFAULT '',
  source_id  TEXT    NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE INDEX notes_topic ON notes(topic_id, archived, updated_at);
CREATE UNIQUE INDEX notes_source ON notes(source, source_id) WHERE source <> '';

CREATE TABLE note_tags (
  note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  tag     TEXT    NOT NULL,
  PRIMARY KEY (note_id, tag)
);

CREATE INDEX note_tags_tag ON note_tags(tag);

-- Full-text index over notes, kept in sync by the triggers below.
CREATE VIRTUAL TABLE notes_fts USING fts5(
  title, content,
  content = 'notes', content_rowid = 'id',
  tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER notes_fts_insert AFTER INSERT ON notes BEGIN
  INSERT INTO notes_fts(rowid, title, content) VALUES (new.id, new.title, new.content);
END;

CREATE TRIGGER notes_fts_delete AFTER DELETE ON notes BEGIN
  INSERT INTO notes_fts(notes_fts, rowid, title, content)
  VALUES ('delete', old.id, old.title, old.content);
END;

CREATE TRIGGER notes_fts_update AFTER UPDATE OF title, content ON notes BEGIN
  INSERT INTO notes_fts(notes_fts, rowid, title, content)
  VALUES ('delete', old.id, old.title, old.content);
  INSERT INTO notes_fts(rowid, title, content) VALUES (new.id, new.title, new.content);
END;

CREATE TABLE sessions (
  token_hash TEXT    PRIMARY KEY,
  expires_at INTEGER NOT NULL
);
