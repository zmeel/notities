-- A note can show its text in up to three newspaper-style columns.
ALTER TABLE notes ADD COLUMN column_count INTEGER NOT NULL DEFAULT 1;
