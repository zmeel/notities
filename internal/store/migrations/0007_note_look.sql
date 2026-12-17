-- A note can override the line spacing, text size and width of the
-- settings page, as text like "leading=loose size=large". Empty means
-- the note follows the settings.
ALTER TABLE notes ADD COLUMN look TEXT NOT NULL DEFAULT '';
