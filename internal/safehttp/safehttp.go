// Package safehttp makes HTTP clients for talking to the apps and outside
// services with credentials in custom headers.
package safehttp

import (
	"errors"
	"net/http"
	"time"
)

// credentialHeaders are the custom headers dockarr sends secrets in. Go's
// client drops Authorization and Cookie when a redirect leaves the host, but
// not these.
var credentialHeaders = []string{"X-Api-Key", "X-Plex-Token"}

// Client returns an HTTP client with timeout that never sends credential
// headers to a host other than the one asked, and follows at most 10 redirects.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: checkRedirect}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if req.URL.Host != via[0].URL.Host {
		for _, h := range credentialHeaders {
			req.Header.Del(h)
		}
	}
	return nil
}
