package downloads

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/wiring"
)

// A queue SABnzbd paused for lack of space says so; one paused by hand, or
// long ago for space, doesn't.
func TestSabPauseReason(t *testing.T) {
	warned := time.Now().Add(-time.Hour)
	text := "Too little diskspace forcing PAUSE"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"warnings":[{"text":"Something else","type":"WARNING","time":%d},{"text":%q,"type":"WARNING","time":%d}]}`, time.Now().Unix(), text, warned.Unix())
	}))
	defer srv.Close()
	s, a := sab{hc: srv.Client()}, wiring.Access{Base: srv.URL, Key: "k"}
	got := s.pauseReason(context.Background(), a, "0.42")
	if !strings.Contains(got, "paused itself at "+warned.Format("15:04")) || !strings.Contains(got, "0.4 GB free now") {
		t.Errorf("space: %q", got)
	}
	warned = time.Now().Add(-13 * time.Hour)
	if got := s.pauseReason(context.Background(), a, "30"); got != "" {
		t.Errorf("an old warning: %q", got)
	}
	text = "Paused by user"
	warned = time.Now()
	if got := s.pauseReason(context.Background(), a, "30"); got != "" {
		t.Errorf("another warning: %q", got)
	}
}
