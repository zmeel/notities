package linkpreview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Limits of what is read from another site. The head of a page, with the
// tags we need, is near the start; a larger page is cut off.
const (
	maxPageBytes  = 1 << 20
	maxImageBytes = 4 << 20
	userAgent     = "Mozilla/5.0 (compatible; Notities link preview)"
)

// ErrNoImage means the address did not give a usable image.
var ErrNoImage = errors.New("not a usable image")

// Fetcher fetches pages and images. The client sets the time limit.
type Fetcher struct {
	Client *http.Client
}

// Page fetches a page and reads its preview. A page that is not HTML, such
// as a PDF, only gets the name of its site.
func (f Fetcher) Page(ctx context.Context, address string) (Preview, error) {
	base, err := url.Parse(address)
	if err != nil {
		return Preview{}, fmt.Errorf("read address: %w", err)
	}
	body, contentType, err := f.get(ctx, address, maxPageBytes)
	if err != nil {
		return Preview{Site: SiteName(base)}, err
	}
	if !strings.Contains(contentType, "html") {
		return Preview{Site: SiteName(base)}, nil
	}
	return Parse(body, base), nil
}

// Image fetches an image and returns it with its MIME type. Only the
// usual web formats are accepted, and nothing larger than a few MB.
func (f Fetcher) Image(ctx context.Context, address string) ([]byte, string, error) {
	body, _, err := f.get(ctx, address, maxImageBytes+1)
	if err != nil {
		return nil, "", err
	}
	mimeType := http.DetectContentType(body)
	usable := []string{"image/jpeg", "image/png", "image/gif", "image/webp"}
	if len(body) > maxImageBytes || !slices.Contains(usable, mimeType) {
		return nil, "", ErrNoImage
	}
	return body, mimeType, nil
}

// get reads at most limit bytes of the answer and its content type.
func (f Fetcher) get(ctx context.Context, address string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", fmt.Errorf("make request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch %s: %w", address, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("fetch %s: status %d", address, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	return body, resp.Header.Get("Content-Type"), err
}
