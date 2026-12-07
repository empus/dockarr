package nas

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"
)

const maxBody = 8 << 20 // larger answers are refused

// client sends read requests to a NAS. It never follows redirects: a NAS
// that's starting or updating redirects to its web UI, which isn't the API.
type client struct {
	base *url.URL
	http *http.Client
}

func newClient(base *url.URL, skipVerify bool) *client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{InsecureSkipVerify: skipVerify} //nolint:gosec // the user's choice, for self-signed certificates
	return &client{base: base, http: &http.Client{
		Transport:     t,
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// getJSON GETs path and decodes its JSON answer into out. Errors name the
// path, never the credentials in header.
func (c *client) getJSON(ctx context.Context, path string, header http.Header, out any) error {
	return c.doJSON(ctx, http.MethodGet, path, header, nil, out)
}

// postJSON sends in as JSON, for APIs that read with POST (GraphQL).
func (c *client) postJSON(ctx context.Context, path string, header http.Header, in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	h := header.Clone()
	h.Set("Content-Type", "application/json")
	return c.doJSON(ctx, http.MethodPost, path, h, bytes.NewReader(b), out)
}

func (c *client) doJSON(ctx context.Context, method, path string, header http.Header, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base.JoinPath(path).String(), body)
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return reachErr(err)
	}
	defer resp.Body.Close()
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch {
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return ErrAuth
	case resp.StatusCode >= 300 && resp.StatusCode < 400, resp.StatusCode >= 502 && resp.StatusCode <= 504, ct == "text/html":
		return ErrUnavailable
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("the NAS answered %s with HTTP %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("the NAS sent an unexpected answer to %s: %w", path, err)
	}
	return nil
}

// reachErr explains a failed connection, pointing at the TLS switch when the
// certificate is the problem.
func reachErr(err error) error {
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	if errors.As(err, &unknown) || errors.As(err, &invalid) || errors.As(err, &host) {
		return errors.New("the NAS's HTTPS certificate can't be verified (NAS boxes usually make their own): turn on Skip certificate verification")
	}
	var uerr *url.Error
	if errors.As(err, &uerr) {
		err = uerr.Err // the URL is known; keep the reason
	}
	return fmt.Errorf("the NAS isn't reachable: %w", err)
}
