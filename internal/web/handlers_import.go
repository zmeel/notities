package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/zmeel/notities/internal/memos"
	"github.com/zmeel/notities/internal/store"
)

func (s *Server) importRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /import", s.importPage)
	mux.HandleFunc("POST /import/preview", s.importPreview)
	mux.HandleFunc("POST /import/run", s.importRun)
}

func (s *Server) importPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "import", "Importeren uit Memos", "")
}

// importPreview stores the uploaded Memos database and shows what an import
// would do. Posting again with the token (to pick another user) reuses the file.
func (s *Server) importPreview(w http.ResponseWriter, r *http.Request) {
	token, err := s.uploadedOrExisting(w, r)
	if err != nil {
		s.render(w, r, "import", "Importeren uit Memos", uploadErrorMessage(err))
		return
	}
	src, err := s.openMemos(r.Context(), token)
	if err != nil {
		s.removeUpload(token)
		s.render(w, r, "import", "Importeren uit Memos", uploadErrorMessage(err))
		return
	}
	defer src.Close()
	preview, err := src.Preview(r.Context(), formID(r, "creator"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "import_preview", "Voorbeeld van de import", s.previewData(token, preview))
}

// openMemos opens an uploaded Memos database. Attachments that Memos kept
// as files are looked for in the memos folder of the data folder.
func (s *Server) openMemos(ctx context.Context, token string) (*memos.Source, error) {
	src, err := memos.Open(ctx, s.uploadPath(token))
	if err != nil {
		return nil, err
	}
	src.LocalDir = s.cfg.MemosDir
	return src, nil
}

var errNoFile = errors.New("no file uploaded")

func uploadErrorMessage(err error) string {
	switch {
	case errors.Is(err, errNoFile):
		return "Kies eerst het bestand memos_prod.db."
	case errors.Is(err, memos.ErrNotMemos):
		return "Dit bestand is geen database van Memos v0.31. Kies het bestand memos_prod.db."
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return fmt.Sprintf("Het bestand is groter dan %d MB.", tooBig.Limit>>20)
	}
	slog.Error("upload memos database", "error", err)
	return "Het bestand kon niet worden gelezen. Probeer het opnieuw."
}

// uploadedOrExisting returns the token of the uploaded file, saving a new
// upload when there is one.
func (s *Server) uploadedOrExisting(w http.ResponseWriter, r *http.Request) (string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUpload)
	if err := r.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return "", err
	}
	if token := r.FormValue("token"); validToken(token) {
		return token, nil
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return "", errNoFile
	}
	defer file.Close()
	return s.saveUpload(file)
}

// saveUpload copies the upload to a file named after a random token.
func (s *Server) saveUpload(file io.Reader) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.cfg.UploadDir, 0o700); err != nil {
		return "", err
	}
	if err := writeNewFile(s.uploadPath(token), file); err != nil {
		s.removeUpload(token)
		return "", err
	}
	return token, nil
}

// writeNewFile copies content into a file that must not exist yet. The error
// of Close counts too: it can mean the file was not completely written.
func writeNewFile(path string, content io.Reader) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, content)
	return errors.Join(err, out.Close())
}

var tokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// validToken accepts only tokens made by newToken, so a form value can never
// point at another file.
func validToken(token string) bool {
	return tokenPattern.MatchString(token)
}

func (s *Server) uploadPath(token string) string {
	return filepath.Join(s.cfg.UploadDir, token+".db")
}

func (s *Server) removeUpload(token string) {
	if err := os.Remove(s.uploadPath(token)); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("remove uploaded file", "error", err)
	}
}

// tagRow is one tag in the preview, with the proposed topic path.
type tagRow struct {
	store.TagCount
	SuggestedPath string
}

type previewData struct {
	Token   string
	Preview memos.Preview
	Rows    []tagRow
}

func (s *Server) previewData(token string, preview memos.Preview) previewData {
	rows := make([]tagRow, 0, len(preview.Tags))
	for _, tag := range preview.Tags {
		rows = append(rows, tagRow{tag, strings.Join(memos.SuggestedPath(tag.Tag), "/")})
	}
	return previewData{Token: token, Preview: preview, Rows: rows}
}

type importDone struct {
	Result memos.Result
}

// importRun imports the uploaded file with the choices from the preview,
// then removes the file.
func (s *Server) importRun(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	if !validToken(token) {
		s.render(w, r, "import", "Importeren uit Memos", "Upload het bestand opnieuw.")
		return
	}
	src, err := s.openMemos(r.Context(), token)
	if err != nil {
		s.render(w, r, "import", "Importeren uit Memos", uploadErrorMessage(err))
		return
	}
	result, err := s.runImport(r, src)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.removeUpload(token)
	s.render(w, r, "import_done", "Import klaar", importDone{Result: result})
}

func (s *Server) runImport(r *http.Request, src *memos.Source) (memos.Result, error) {
	defer src.Close()
	opts := importOptions(r)
	opts.Files = s.files
	return memos.Import(r.Context(), src, s.store, opts)
}

// importOptions reads the preview form. Every tag row sends three values in
// the same order: the tag, the choice ("" unsorted, "new" or a topic id)
// and the path for a new topic.
func importOptions(r *http.Request) memos.Options {
	opts := memos.Options{
		CreatorID:    formID(r, "creator"),
		SkipArchived: r.FormValue("skip_archived") == "1",
		Targets:      make(map[string]memos.Target),
	}
	tags, choices, paths := r.PostForm["tag"], r.PostForm["choice"], r.PostForm["path"]
	for i := 0; i < len(tags) && i < len(choices) && i < len(paths); i++ {
		if target, ok := importTarget(choices[i], paths[i]); ok {
			opts.Targets[tags[i]] = target
		}
	}
	return opts
}

func importTarget(choice, path string) (memos.Target, bool) {
	if choice == "new" {
		names := splitPath(path)
		return memos.Target{NewPath: names}, len(names) > 0
	}
	id, err := strconv.ParseInt(choice, 10, 64)
	if err != nil || id <= 0 {
		return memos.Target{}, false
	}
	return memos.Target{TopicID: id}, true
}
