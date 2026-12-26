-- A change that the server refused left a version of the contact behind, the
-- same as the contact still is. It holds nothing to go back to, but does keep
-- the note from going away along with the contact.
DELETE FROM contact_versions WHERE vcard =
  (SELECT vcard FROM contacts WHERE contacts.note_id = contact_versions.note_id AND gone = 0);
