// Package dav reads and writes contacts on a CardDAV server such as Synology
// Contacts, and reads appointments on a CalDAV server such as Synology
// Calendar. A change always names the version it is based on, so the server
// refuses it when the contact changed in the meantime.
package dav

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	requestTimeout = time.Minute
	maxResponse    = 128 << 20 // contacts can carry photos
)

// Errors the user can do something about.
var (
	ErrLogin    = errors.New("the server refuses the user name or password")
	ErrRedirect = errors.New("the server sends this address on to another one")
	ErrNoBooks  = errors.New("no address book found at this address")
	ErrNoEvents = errors.New("no calendar found at this address")
	ErrChanged  = errors.New("the contact changed on the server in the meantime")
	ErrGone     = errors.New("the contact is no longer on the server")
	ErrReadOnly = errors.New("the server does not let this user change the address book")
)

// Client talks to one server.
type Client struct {
	http     *http.Client
	base     *url.URL
	user     string
	password string
}

// New prepares a client for the address of an address book, a calendar or an
// account. With checkCertificate false it accepts the certificate a NAS made
// itself.
func New(address, user, password string, checkCertificate bool) (*Client, error) {
	base, err := url.Parse(address)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		// The address itself stays out of the error: it may hold a password.
		return nil, errors.New("not an address that starts with http:// or https://")
	}
	if user == "" || password == "" {
		return nil, errors.New("the user name or password is missing")
	}
	base.User, base.RawQuery, base.Fragment = nil, "", ""
	return &Client{http: newHTTPClient(checkCertificate), base: base, user: user, password: password}, nil
}

// newHTTPClient makes a client that follows no redirects: Go would turn a
// PROPFIND into a GET, and the password should not travel to another address.
func newHTTPClient(checkCertificate bool) *http.Client {
	transport := &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: !checkCertificate}, //nolint:gosec // the user's choice, for a NAS at home
		TLSHandshakeTimeout: 10 * time.Second,
	}
	keep := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &http.Client{Timeout: requestTimeout, Transport: transport, CheckRedirect: keep}
}

// propfind asks for properties of the address in href; depth "1" also asks
// for those of everything directly in it.
func (c *Client) propfind(ctx context.Context, href, depth, props string) ([]response, error) {
	body := `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:" xmlns:c="` + cardNamespace + `" xmlns:cal="` + calNamespace +
		`"><d:prop>` + props + `</d:prop></d:propfind>`
	return c.send(ctx, "PROPFIND", href, depth, body)
}

// send asks the server something and reads the answer, a list of responses.
func (c *Client) send(ctx context.Context, method, href, depth, body string) ([]response, error) {
	header := map[string]string{"Content-Type": "application/xml; charset=utf-8", "Depth": depth}
	res, err := c.do(ctx, method, href, header, body)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return readAnswer(method, res)
}

// do sends one request. The caller closes the body of the answer.
func (c *Client) do(ctx context.Context, method, href string, header map[string]string, body string) (*http.Response, error) {
	target, err := c.resolve(href)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("prepare %s: %w", method, err)
	}
	req.SetBasicAuth(c.user, c.password)
	for name, value := range header {
		req.Header.Set(name, value)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contact the server: %w", err)
	}
	return res, nil
}

func readAnswer(method string, res *http.Response) ([]response, error) {
	switch {
	case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden:
		return nil, ErrLogin
	case res.StatusCode >= 300 && res.StatusCode < 400:
		return nil, ErrRedirect
	case res.StatusCode != http.StatusMultiStatus:
		return nil, fmt.Errorf("%s: the server answers %s", method, res.Status)
	}
	var answer multistatus
	if err := xml.NewDecoder(io.LimitReader(res.Body, maxResponse)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("read the answer to %s: %w", method, err)
	}
	return answer.Responses, nil
}

// resolve turns an href from the server into a full address. It only takes
// the path from the href, so the password always goes to the same server.
func (c *Client) resolve(href string) (string, error) {
	parsed, err := c.base.Parse(href)
	if err != nil {
		return "", fmt.Errorf("read an address from the server: %w", err)
	}
	parsed.Scheme, parsed.Host, parsed.User = c.base.Scheme, c.base.Host, nil
	return parsed.String(), nil
}
