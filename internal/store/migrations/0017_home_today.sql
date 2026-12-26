-- The home page has a panel with the appointments of today. A layout that was
-- saved before gets it too, in a row of its own above the others.
UPDATE settings SET value = 'today;' || value WHERE key = 'home_layout' AND value <> '';
UPDATE settings SET value = 'today' WHERE key = 'home_layout' AND value = '';
