package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// KindContact marks a contact: its title and details come from a CardDAV
// server, its content is written by the user.
const KindContact = "contact"

// Contact is what the database keeps of a contact besides its note.
type Contact struct {
	NoteID  int64
	Href    string // the address on the server
	ETag    string // changes with every change on the server
	VCard   string
	Name    string // the title of the note
	Org     string
	Phone   string // the number to show in a list
	Search  string // all details, to search in
	Numbers string // the phone numbers as digits only, separated by spaces
	Gone    bool   // no longer on the server; the note was kept
}

const contactColumns = `note_id, href, etag, vcard, title, org, phone, search, numbers, gone`

func scanContact(row rowScanner) (Contact, error) {
	var c Contact
	err := row.Scan(&c.NoteID, &c.Href, &c.ETag, &c.VCard, &c.Name, &c.Org, &c.Phone, &c.Search, &c.Numbers, &c.Gone)
	return c, err
}

// Contact returns the details of the contact with this note, or ErrNotFound.
func (s *Store) Contact(ctx context.Context, noteID int64) (Contact, error) {
	const query = `SELECT ` + contactColumns + ` FROM contacts JOIN notes ON notes.id = note_id WHERE note_id = ?`
	contact, err := scanContact(s.db.QueryRowContext(ctx, query, noteID))
	if errors.Is(err, sql.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	if err != nil {
		return Contact{}, fmt.Errorf("load contact %d: %w", noteID, err)
	}
	return contact, nil
}

// ContactByHref returns the contact at an address on the server, or
// ErrNotFound.
func (s *Store) ContactByHref(ctx context.Context, href string) (Contact, error) {
	contacts, err := s.contactsWhere(ctx, `href = ?`, href)
	for _, contact := range contacts {
		return contact, nil
	}
	return Contact{}, cmp.Or(err, ErrNotFound)
}

// Contacts returns the details of all contacts by note id.
func (s *Store) Contacts(ctx context.Context) (map[int64]Contact, error) {
	return s.contactsWhere(ctx, `1 = 1`)
}

// ContactsInTopic returns the details of the active contacts directly in a
// topic, by note id.
func (s *Store) ContactsInTopic(ctx context.Context, topicID int64) (map[int64]Contact, error) {
	return s.contactsWhere(ctx, `topic_id = ? AND archived = 0`, topicID)
}

func (s *Store) contactsWhere(ctx context.Context, where string, args ...any) (map[int64]Contact, error) {
	query := `SELECT ` + contactColumns + ` FROM contacts JOIN notes ON notes.id = note_id WHERE ` + where
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list contacts: %w", err)
	}
	defer rows.Close()
	contacts := map[int64]Contact{}
	for rows.Next() {
		contact, err := scanContact(rows)
		if err != nil {
			return nil, fmt.Errorf("scan contact: %w", err)
		}
		contacts[contact.NoteID] = contact
	}
	return contacts, rows.Err()
}

// ContactETags returns the ETag of every contact by its address on the
// server, except those that are gone from it.
func (s *Store) ContactETags(ctx context.Context) (map[string]string, error) {
	contacts, err := s.contactsWhere(ctx, `gone = 0`)
	tags := make(map[string]string, len(contacts))
	for _, contact := range contacts {
		tags[contact.Href] = contact.ETag
	}
	return tags, err
}

// SaveContacts stores contacts as they are on the server now. A new one gets
// a note in the topic; of a known one only the name and details change.
func (s *Store) SaveContacts(ctx context.Context, topicID int64, contacts []Contact) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, contact := range contacts {
			if err := saveContact(ctx, tx, topicID, contact); err != nil {
				return err
			}
		}
		return nil
	})
}

func saveContact(ctx context.Context, q querier, topicID int64, c Contact) error {
	err := q.QueryRowContext(ctx, `SELECT note_id FROM contacts WHERE href = ?`, c.Href).Scan(&c.NoteID)
	if errors.Is(err, sql.ErrNoRows) {
		c.NoteID, err = insertNote(ctx, q, Note{TopicID: topicID, Title: c.Name, Kind: KindContact})
	} else if err == nil {
		err = renameContact(ctx, q, c)
	}
	if err != nil {
		return fmt.Errorf("save the note of a contact: %w", err)
	}
	const save = `INSERT INTO contacts (note_id, href, etag, vcard, org, phone, search, numbers)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (note_id) DO UPDATE SET etag = excluded.etag, vcard = excluded.vcard, org = excluded.org,
			phone = excluded.phone, search = excluded.search, numbers = excluded.numbers, gone = 0`
	if _, err := q.ExecContext(ctx, save, c.NoteID, c.Href, c.ETag, c.VCard, c.Org, c.Phone, c.Search, c.Numbers); err != nil {
		return fmt.Errorf("save the details of a contact: %w", err)
	}
	return nil
}

// renameContact gives the note the name on the server. A contact that was
// gone and is back leaves the archive.
func renameContact(ctx context.Context, q querier, c Contact) error {
	const update = `UPDATE notes SET title = ?, archived = CASE
		WHEN (SELECT gone FROM contacts WHERE note_id = notes.id) = 1 THEN 0 ELSE archived END WHERE id = ?`
	if _, err := q.ExecContext(ctx, update, c.Name, c.NoteID); err != nil {
		return err
	}
	var content string
	if err := q.QueryRowContext(ctx, `SELECT content FROM notes WHERE id = ?`, c.NoteID).Scan(&content); err != nil {
		return err
	}
	return saveLinks(ctx, q, c.NoteID, c.Name, content)
}

// untouched selects contacts the user added nothing to and never changed
// here.
const untouched = `SELECT id FROM notes WHERE kind = '` + KindContact + `' AND trim(content) = '' AND pinned = 0
	AND NOT EXISTS (SELECT 1 FROM attachments WHERE attachments.note_id = notes.id)
	AND NOT EXISTS (SELECT 1 FROM note_versions WHERE note_versions.note_id = notes.id)
	AND NOT EXISTS (SELECT 1 FROM contact_versions WHERE contact_versions.note_id = notes.id)`

// DropContacts handles contacts that are no longer on the server. A note the
// user added nothing to is deleted; any other goes to the archive, so what
// the user wrote is never lost.
func (s *Store) DropContacts(ctx context.Context, hrefs []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, href := range hrefs {
			if err := dropContact(ctx, tx, href); err != nil {
				return fmt.Errorf("drop a contact: %w", err)
			}
		}
		return nil
	})
}

func dropContact(ctx context.Context, q querier, href string) error {
	const noteID = `(SELECT note_id FROM contacts WHERE href = ?)`
	if _, err := q.ExecContext(ctx, `DELETE FROM notes WHERE id = `+noteID+` AND id IN (`+untouched+`)`, href); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE notes SET archived = 1 WHERE id = `+noteID, href); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE contacts SET gone = 1 WHERE href = ?`, href)
	return err
}

// MoveUnsortedContacts puts the contacts without a topic in this one.
func (s *Store) MoveUnsortedContacts(ctx context.Context, topicID int64) error {
	const update = `UPDATE notes SET topic_id = ? WHERE topic_id IS NULL AND kind = '` + KindContact + `'`
	if _, err := s.db.ExecContext(ctx, update, topicID); err != nil {
		return fmt.Errorf("move contacts to topic %d: %w", topicID, err)
	}
	return nil
}

// keepContactName replaces the title in the input by the name of a contact:
// that comes from the server and cannot change here.
func keepContactName(ctx context.Context, q querier, id int64, in *NoteInput) error {
	const query = `SELECT title FROM notes WHERE id = ? AND kind = '` + KindContact + `'`
	err := q.QueryRowContext(ctx, query, id).Scan(&in.Title)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load the name of contact %d: %w", id, err)
	}
	return nil
}

// contactIndex holds the details of contacts.
func contactIndex() searchIndex { return searchIndex{"contacts_fts", 0, "1.0, 1.0"} }

// phoneQuery is a search for a phone number, however it is written.
var phoneQuery = regexp.MustCompile(`^\+?[0-9][0-9 ().-]{2,}$`)

// contactMatch is matchExpression for contacts: a phone number is searched
// as one word of digits, so spaces do not matter.
func contactMatch(query string) string {
	query = strings.TrimSpace(query)
	if phoneQuery.MatchString(query) {
		query = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "", "+", "").Replace(query)
		query = strings.TrimPrefix(query, "00")
	}
	return matchExpression(query)
}
