-- /api/log may only add lines to notes that it made itself. Such a note has
-- source 'api' and its title key as source_id: one log note per title.
-- Log notes made before this migration are recognized by their first line,
-- which the API wrote: "- 2026-12-17 09:30:12 · ...". When several notes
-- share a title, the active, most recently changed one becomes the log note.
UPDATE notes SET source = 'api', source_id = title_key
WHERE id IN (
  SELECT id FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY title_key ORDER BY archived, updated_at DESC) AS pick
    FROM notes
    WHERE source = '' AND title_key <> ''
      AND content GLOB '- [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9] ·*'
  ) WHERE pick = 1
);
