package githubfeed

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestOrgScopeCacheAndBackoff(t *testing.T) {
	var requests atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/search/issues":
			if q := r.URL.Query().Get("q"); q != `org:scoifa is:public is:open is:issue label:"good first issue"` {
				t.Errorf("unsafe query scope: %q", q)
			}
			fmt.Fprint(w, `{"items":[{"title":"Test docs", "html_url":"https://github.com/scoifa/workshops/issues/1"},{"title":"bad link","html_url":"https://github.com/other/repo/issues/1"}]}`)
		default:
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer s.Close()
	f, err := New("scoifa")
	if err != nil {
		t.Fatal(err)
	}
	f.base = s.URL
	for range 2 {
		items, err := f.Browse(t.Context(), "issues", "")
		if err != nil || len(items) != 1 || items[0].Title != "Test docs" {
			t.Fatalf("issues: %+v, %v", items, err)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("results were not cached")
	}
	if _, err := f.Browse(t.Context(), "release", "../other"); !errors.Is(err, ErrRepo) {
		t.Fatal("accepted invalid repository path")
	}
	for range 2 {
		if _, err := f.Browse(t.Context(), "projects", ""); !errors.Is(err, ErrBusy) {
			t.Fatalf("rate limit: %v", err)
		}
	}
	if requests.Load() != 2 {
		t.Fatal("GitHub called while rate-limited")
	}
}
