-- A link note collects links sent from a phone; each line is one link.
ALTER TABLE notes ADD COLUMN kind TEXT NOT NULL DEFAULT '';

-- What the page behind a link looks like, read once when the link came in.
-- The image is a file in the files folder, named after its SHA-256.
CREATE TABLE link_previews (
  url          TEXT PRIMARY KEY,
  title        TEXT NOT NULL DEFAULT '',
  description  TEXT NOT NULL DEFAULT '',
  site         TEXT NOT NULL DEFAULT '',
  image_sha256 TEXT NOT NULL DEFAULT '',
  image_type   TEXT NOT NULL DEFAULT '',
  fetched_at   INTEGER NOT NULL
);
