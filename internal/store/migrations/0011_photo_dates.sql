-- When each photo in the library of Synology Photos was taken, so photos can
-- be found by date in all folders. The app makes this list from the photos
-- themselves; size and modified tell whether a photo changed since.
CREATE TABLE photo_dates (
  path     TEXT PRIMARY KEY,   -- from the top of the library
  taken    TEXT NOT NULL,      -- local time, as "2026-12-20 10:11:12"
  size     INTEGER NOT NULL,
  modified INTEGER NOT NULL    -- Unix time
) WITHOUT ROWID;
CREATE INDEX photo_dates_taken ON photo_dates(taken);
