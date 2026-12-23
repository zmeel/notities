-- The width of the text got the choice 'auto': it suits the chosen style.
-- Until now 'full' was the default and was stored on every save, so it says
-- nothing about a choice. In the standard style both look the same.
UPDATE settings SET value = 'auto' WHERE key = 'note_width' AND value = 'full';
