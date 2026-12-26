package carddav

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// errNoETag stops a change that cannot name the version it is based on.
var errNoETag = errors.New("the server gave no version for this contact")

// Create adds a contact at a new address. It never overwrites one.
func (c *Client) Create(ctx context.Context, href, data string) error {
	return c.write(ctx, http.MethodPut, href, map[string]string{"If-None-Match": "*"}, data)
}

// Replace writes a contact, provided it still has this ETag on the server.
func (c *Client) Replace(ctx context.Context, href, etag, data string) error {
	if etag == "" {
		return errNoETag
	}
	return c.write(ctx, http.MethodPut, href, map[string]string{"If-Match": etag}, data)
}

// Delete removes a contact, provided it still has this ETag on the server.
func (c *Client) Delete(ctx context.Context, href, etag string) error {
	if etag == "" {
		return errNoETag
	}
	return c.write(ctx, http.MethodDelete, href, map[string]string{"If-Match": etag}, "")
}

func (c *Client) write(ctx context.Context, method, href string, header map[string]string, data string) error {
	if data != "" {
		header["Content-Type"] = "text/vcard; charset=utf-8"
	}
	res, err := c.do(ctx, method, href, header, data)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return writeError(method, res)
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
		return ErrReadOnly
	case code == http.StatusNotFound, code == http.StatusGone:
		return ErrGone
	case code == http.StatusPreconditionFailed:
		return ErrChanged
	}
	return fmt.Errorf("%s: the server answers %s", method, res.Status)
}
