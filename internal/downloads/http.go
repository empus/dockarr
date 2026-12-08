package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// statusError is a non-2xx answer.
type statusError struct {
	app  string
	code int
	body string
}

func (e *statusError) Error() string {
	if e.code == http.StatusUnauthorized {
		return e.app + " refused dockarr's API key: apply it again on the Stack page"
	}
	return fmt.Sprintf("%s: HTTP %d %s", e.app, e.code, strings.TrimSpace(e.body))
}

// do sends req and decodes a JSON answer into out (when not nil).
func do(hc *http.Client, app string, req *http.Request, out any) error {
	res, err := hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // SABnzbd's URL holds its API key
		}
		return fmt.Errorf("reach %s: %w", app, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("read %s: %w", app, err)
	}
	if res.StatusCode/100 != 2 {
		if len(raw) > 200 {
			raw = raw[:200]
		}
		return &statusError{app, res.StatusCode, string(raw)}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: unexpected answer: %w", app, err)
	}
	return nil
}

// arr calls Sonarr's or Radarr's v3 API.
type arr struct {
	hc   *http.Client
	app  string
	base string
	key  string
}

func (a arr) call(ctx context.Context, method, path string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, a.base+"/api/v3"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", a.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return do(a.hc, appName(a.app), req, out)
}

func (a arr) get(ctx context.Context, path string, out any) error {
	return a.call(ctx, http.MethodGet, path, nil, out)
}

func (a arr) send(ctx context.Context, method, path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.call(ctx, method, path, strings.NewReader(string(b)), nil)
}

func appName(id string) string {
	switch id {
	case Sonarr:
		return "Sonarr"
	case Radarr:
		return "Radarr"
	case Qbit:
		return "qBittorrent"
	case Sab:
		return "SABnzbd"
	}
	return id
}
