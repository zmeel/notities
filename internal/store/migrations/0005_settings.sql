-- Settings the user can change on the settings page, as text by name.
-- A missing row means the default, which the web package knows.
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
