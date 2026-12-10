package safehttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A redirect to the same host keeps the API key; one to another host drops it.
func TestRedirectDropsCredentials(t *testing.T) {
	var got []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, "other:"+r.Header.Get("X-Api-Key")+r.Header.Get("X-Plex-Token"))
	}))
	defer other.Close()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path+":"+r.Header.Get("X-Api-Key"))
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/same", http.StatusFound)
		case "/same":
			http.Redirect(w, r, other.URL+"/away", http.StatusFound)
		}
	}))
	defer app.Close()

	req, _ := http.NewRequest("GET", app.URL+"/start", nil)
	req.Header.Set("X-Api-Key", "secret")
	req.Header.Set("X-Plex-Token", "token")
	res, err := Client(5 * time.Second).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	want := []string{"/start:secret", "/same:secret", "other:"}
	if len(got) != len(want) {
		t.Fatalf("requests = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d = %q, want %q", i, got[i], want[i])
		}
	}
}
