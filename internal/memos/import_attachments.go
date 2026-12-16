package memos

import (
	"context"
	"errors"
	"io"
	"mime"
	"path/filepath"

	"github.com/zmeel/notities/internal/store"
)

// FileSaver keeps the content of attachments; files.Store is one.
type FileSaver interface {
	Save(r io.Reader) (hash string, size int64, err error)
}

// importAttachments adds the attachments of the imported memos to their
// notes. It also works for notes from an earlier import, so importing
// again brings in attachments that were skipped before.
func importAttachments(ctx context.Context, src *Source, im *store.Importer, saver FileSaver, memos []*Memo, result *Result) error {
	if saver == nil {
		return nil
	}
	noteOf := owners(memos)
	list, err := src.attachments(ctx, noteOf)
	if err != nil {
		return err
	}
	for _, a := range list {
		if err := importAttachment(ctx, src, im, saver, a, noteOf[a.MemoID], result); err != nil {
			return err
		}
	}
	return nil
}

func importAttachment(ctx context.Context, src *Source, im *store.Importer, saver FileSaver, a Attachment, noteUID string, result *Result) error {
	known, err := im.HasAttachment(ctx, sourceName, a.UID)
	if err != nil || known {
		return err
	}
	attachment, err := saveAttachment(ctx, src, saver, a)
	if errors.Is(err, errNoLocalFile) {
		result.SkippedAttachments++
		return nil
	}
	if err != nil {
		return err
	}
	added, err := im.AddAttachment(ctx, attachment, noteUID)
	if added {
		result.Attachments++
	}
	return err
}

// saveAttachment copies the content of a Memos attachment into the file
// store. External attachments have no content to copy.
func saveAttachment(ctx context.Context, src *Source, saver FileSaver, a Attachment) (store.Attachment, error) {
	if a.Storage == external {
		return store.Attachment{}, errNoLocalFile
	}
	content, err := src.open(ctx, a)
	if err != nil {
		return store.Attachment{}, err
	}
	defer content.Close()
	result := store.Attachment{Filename: a.Filename, MimeType: attachmentType(a),
		Source: sourceName, SourceID: a.UID, CreatedAt: a.Created}
	result.SHA256, result.Size, err = saver.Save(content)
	return result, err
}

// attachmentType is the type Memos recorded, or a guess from the name.
func attachmentType(a Attachment) string {
	if a.Type != "" {
		return a.Type
	}
	if byExtension := mime.TypeByExtension(filepath.Ext(a.Filename)); byExtension != "" {
		return byExtension
	}
	return "application/octet-stream"
}
