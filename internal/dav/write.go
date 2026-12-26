package dav

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// errNoETag stops a change that cannot name the version it is based on.
var errNoETag = errors.New("the server gave no version for this")

// Create adds a contact or appointment at a new address. It never overwrites one.
func (c *Client) Create(ctx context.Context, href, data string) error {
	return c.write(ctx, http.MethodPut, href, map[string]string{"If-None-Match": "*"}, data)
}

// Replace writes a contact or appointment, provided it still has this ETag on the server.
func (c *Client) Replace(ctx context.Context, href, etag, data string) error {
	if etag == "" {
		return errNoETag
	}
	return c.write(ctx, http.MethodPut, href, map[string]string{"If-Match": etag}, data)
}

// Delete removes a contact or appointment, provided it still has this ETag on the server.
func (c *Client) Delete(ctx context.Context, href, etag string) error {
	if etag == "" {
		return errNoETag
	}
	return c.write(ctx, http.MethodDelete, href, map[string]string{"If-Match": etag}, "")
}

func (c *Client) write(ctx context.Context, method, href string, header map[string]string, data string) error {
	if data != "" {
		header["Content-Type"] = contentType(data)
	}
	res, err := c.do(ctx, method, href, header, data)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return writeError(method, res)
}

func contentType(data string) string {
	if strings.HasPrefix(data, "BEGIN:VCALENDAR") {
		return "text/calendar; charset=utf-8"
	}
	return "text/vcard; charset=utf-8"
}

// ReadBackPause is how long ReadBack waits between attempts.
const ReadBackPause = 700 * time.Millisecond

const readBackTries = 4 // a server can take a moment before it shows a change

// ReadBack returns something as the server has it after a change; before that
// it had the ETag old. The change is done by then. So when the server does
// not show it yet, the result is what was sent, without an ETag: then the
// next sync reads it again.
func ReadBack(sent Item, old string, pause time.Duration, read func() ([]Item, error)) Item {
	sent.ETag = ""
	for try := range readBackTries {
		if try > 0 {
			time.Sleep(pause)
		}
		items, err := read()
		if err == nil && len(items) == 1 && items[0].ETag != old {
			return items[0]
		}
		slog.Info("the server does not show a change yet", "attempt", try+1, "error", err)
	}
	return sent
}

var uidShape = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// IsUID reports whether an id looks like one of NewUID.
func IsUID(uid string) bool { return uidShape.MatchString(uid) }

// NewUID makes a random id for a contact or appointment, in the usual form
// of a UUID.
func NewUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails, see crypto/rand
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	id := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", id[:8], id[8:12], id[12:16], id[16:20], id[20:])
}

func writeError(method string, res *http.Response) error {
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		return nil
	case code >= 300 && code < 400:
		return ErrRedirect
	case code == http.StatusUnauthorized:
		return ErrLogin
	case code == http.StatusForbidden, code == http.StatusMethodNotAllowed:
		return fmt.Errorf("%w: %s gives %s", ErrReadOnly, method, res.Status)
	case code == http.StatusNotFound, code == http.StatusGone:
		return ErrGone
	case code == http.StatusPreconditionFailed:
		return ErrChanged
	}
	return fmt.Errorf("%s: the server answers %s", method, res.Status)
}
