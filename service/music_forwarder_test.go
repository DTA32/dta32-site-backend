package service

import (
	"github.com/dta32/dta32-site-backend/client"

	"github.com/dta32/dta32-site-backend/model"

	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeOutbox struct {
	mu    sync.Mutex
	items []model.OutboxItem
	marks map[int64]string
	errs  map[int64]string
}

func (f *fakeOutbox) Pending(_ context.Context, limit int, _ time.Time) ([]model.OutboxItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.OutboxItem
	for _, it := range f.items {
		if st, ok := f.marks[it.ListenID]; (!ok || st == "pending") && len(out) < limit {
			out = append(out, it)
		}
	}
	return out, nil
}

func (f *fakeOutbox) Mark(_ context.Context, id int64, state, lastErr string, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marks[id], f.errs[id] = state, lastErr
	return nil
}

func (f *fakeOutbox) Counts(context.Context) (map[string]int, error) { return nil, nil }

func newFake(n int) *fakeOutbox {
	f := &fakeOutbox{marks: map[int64]string{}, errs: map[int64]string{}}
	for i := 1; i <= n; i++ {
		f.items = append(f.items, model.OutboxItem{ListenID: int64(i), Track: model.ScrobbleTrack{Artist: "Hindia", Title: fmt.Sprint("Song ", i), PlayedAt: time.Now()}})
	}
	return f
}

func fakeLastFM(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) *client.LastFM {
	srv := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(srv.Close)
	lf := client.NewLastFM("key", "secret", "sk")
	lf.Endpoint = srv.URL
	return lf
}

func TestForwarderSendsAndRecordsIgnored(t *testing.T) {
	store := newFake(2)
	lf := fakeLastFM(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("method") != "track.scrobble" || r.Form.Get("sk") != "sk" || r.Form.Get("track[1]") != "Song 2" || r.Form.Get("api_sig") == "" {
			t.Errorf("bad request: %v", r.Form)
		}
		fmt.Fprint(w, `{"scrobbles":{"scrobble":[{"ignoredMessage":{"code":"0","#text":""}},{"ignoredMessage":{"code":"1","#text":"Artist was ignored"}}]}}`)
	})
	f := NewForwarder(store, lf)
	if d := f.flush(context.Background()); d != 0 {
		t.Fatalf("unexpected retry %v", d)
	}
	if store.marks[1] != "sent" || store.marks[2] != "ignored" || store.errs[2] != "Artist was ignored" {
		t.Fatalf("marks %v errs %v", store.marks, store.errs)
	}
	if st, _ := f.Status(); st != ForwarderOK {
		t.Fatalf("state %s", st)
	}
}

func TestForwarderBacksOffOnTemporaryError(t *testing.T) {
	store := newFake(1)
	lf := fakeLastFM(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"error":11,"message":"Service Offline"}`)
	})
	f := NewForwarder(store, lf)
	d1 := f.flush(context.Background())
	d2 := f.flush(context.Background())
	if d1 != minBackoff || d2 != 2*minBackoff {
		t.Fatalf("backoff %v then %v", d1, d2)
	}
	if store.marks[1] != "pending" || !strings.Contains(store.errs[1], "Service Offline") {
		t.Fatalf("row must stay pending with error: %v %v", store.marks, store.errs)
	}
	if st, _ := f.Status(); st != ForwarderBackoff {
		t.Fatalf("state %s", st)
	}
}

func TestForwarderStopsOnRevokedSession(t *testing.T) {
	store := newFake(1)
	lf := fakeLastFM(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":9,"message":"Invalid session key"}`)
	})
	f := NewForwarder(store, lf)
	f.flush(context.Background())
	if st, _ := f.Status(); st != ForwarderNeedsReauth {
		t.Fatalf("state %s", st)
	}
	if _, marked := store.marks[1]; marked {
		t.Fatal("row must stay untouched (pending) until re-auth")
	}
}

func TestForwarderFailsPermanentErrors(t *testing.T) {
	store := newFake(1)
	lf := fakeLastFM(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":6,"message":"Invalid parameters"}`)
	})
	f := NewForwarder(store, lf)
	f.flush(context.Background())
	if store.marks[1] != "failed" {
		t.Fatalf("marks %v", store.marks)
	}
}

func TestForwarderDisabledWithoutSession(t *testing.T) {
	if st, _ := NewForwarder(newFake(0), client.NewLastFM("k", "s", "")).Status(); st != ForwarderDisabled {
		t.Fatalf("state %s", st)
	}
}
