-- New log lines now go to the top of a log note. Turn the lines of the log
-- notes that exist around, so each note reads newest first throughout.
-- Empty lines are dropped; a log note only has log lines.
WITH RECURSIVE lines(id, n, line, rest) AS (
  SELECT id, 0, '', content || char(10) FROM notes WHERE source = 'api'
  UNION ALL
  SELECT id, n + 1, substr(rest, 1, instr(rest, char(10)) - 1), substr(rest, instr(rest, char(10)) + 1)
  FROM lines WHERE rest <> ''
)
UPDATE notes SET content = (
  SELECT group_concat(line, char(10) ORDER BY n DESC) || char(10)
  FROM lines WHERE lines.id = notes.id AND n > 0 AND line <> ''
)
WHERE source = 'api' AND trim(content, char(10)) <> '';
