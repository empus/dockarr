// Package registry lists an image's tags from its registry (Docker Hub,
// GHCR and others), anonymously, with the registry API's tags list and the
// bearer token its challenge points to.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxPages bounds how many pages of tags are read (1000 a page).
const maxPages = 30

// retries is how often a request the registry turns away for too many
// requests (HTTP 429) is tried again, waiting what it asks or backoff,
// doubling, at most maxWait each time.
const retries = 3

var (
	backoff = 5 * time.Second
	maxWait = time.Minute
)

// Client lists tags.
type Client struct {
	HTTP *http.Client
	// Base overrides a registry's address, e.g. in tests.
	Base map[string]string
}

// locate splits an image into its registry's API address and repository.
func (c *Client) locate(image string) (string, string) {
	host, repo, ok := strings.Cut(image, "/")
	if !ok || !strings.ContainsAny(host, ".:") && host != "localhost" {
		host, repo = "docker.io", image
		if !strings.Contains(repo, "/") {
			repo = "library/" + repo
		}
	}
	switch host {
	case "docker.io":
		host = "registry-1.docker.io"
	case "lscr.io": // LinuxServer's images are on GHCR too
		host = "ghcr.io"
	}
	if b, ok := c.Base[host]; ok {
		return b, repo
	}
	return "https://" + host, repo
}

// Tags returns every tag of an image, e.g. "lscr.io/linuxserver/sonarr".
func (c *Client) Tags(ctx context.Context, image string) ([]string, error) {
	base, repo := c.locate(image)
	next := base + "/v2/" + repo + "/tags/list?n=1000"
	var tags []string
	token := ""
	for page := 0; next != "" && page < maxPages; page++ {
		resp, err := c.getRetry(ctx, next, token)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && token == "" {
			resp.Body.Close()
			if token, err = c.token(ctx, resp.Header.Get("WWW-Authenticate")); err != nil {
				return nil, err
			}
			page--
			continue
		}
		var body struct{ Tags []string }
		err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body)
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			return nil, errors.New("the registry is limiting requests from this address (HTTP 429)")
		case resp.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("the registry answered HTTP %d", resp.StatusCode)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", image, err)
		}
		tags = append(tags, body.Tags...)
		next = nextPage(base, resp.Header.Get("Link"))
	}
	return tags, nil
}

// getRetry is get, tried again while the registry answers 429.
func (c *Client) getRetry(ctx context.Context, u, token string) (*http.Response, error) {
	wait := backoff
	for try := 0; ; try++ {
		resp, err := c.get(ctx, u, token)
		if err != nil || resp.StatusCode != http.StatusTooManyRequests || try == retries {
			return resp, err
		}
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			wait = time.Duration(s) * time.Second
		}
		resp.Body.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(min(wait, maxWait)):
		}
		wait *= 2
	}
}

func (c *Client) get(ctx context.Context, u, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.HTTP.Do(req)
}

var param = regexp.MustCompile(`(\w+)="([^"]*)"`)

// token gets an anonymous pull token from the realm a 401 names.
func (c *Client) token(ctx context.Context, challenge string) (string, error) {
	scheme, rest, _ := strings.Cut(challenge, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", errors.New("the registry wants a login")
	}
	p := map[string]string{}
	for _, m := range param.FindAllStringSubmatch(rest, -1) {
		p[m[1]] = m[2]
	}
	realm, err := url.Parse(p["realm"])
	if err != nil || realm.Host == "" {
		return "", errors.New("the registry's sign-in address is missing")
	}
	q := realm.Query()
	for _, k := range []string{"service", "scope"} {
		if p[k] != "" {
			q.Set(k, p[k])
		}
	}
	realm.RawQuery = q.Encode()
	resp, err := c.getRetry(ctx, realm.String(), "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var t struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&t); err != nil || resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the registry refused a token (HTTP %d)", resp.StatusCode)
	}
	if t.Token != "" {
		return t.Token, nil
	}
	return t.AccessToken, nil
}

var link = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// nextPage is the next page's address from a Link header, or "".
func nextPage(base, header string) string {
	m := link.FindStringSubmatch(header)
	if m == nil {
		return ""
	}
	u, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	b, _ := url.Parse(base)
	return b.ResolveReference(u).String()
}
