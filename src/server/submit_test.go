package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/casapps/casman/src/server/handler"
)

func TestSubmitRegistryReplaysTheFirstResult(t *testing.T) {
	registry := newSubmitRegistry()
	var calls atomic.Int32
	handler := registry.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.Redirect(w, r, "/done", http.StatusSeeOther)
	}))

	for range 2 {
		request := httptest.NewRequest(http.MethodPost, "/server/contact", strings.NewReader(url.Values{
			"submit_id": {strings.Repeat("a", 64)},
		}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/done" {
			t.Fatalf("replayed response = %d, location %q", response.Code, response.Header().Get("Location"))
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler calls = %d, want 1", got)
	}
}

func TestSubmitRegistryRejectsMissingAndMalformedIDs(t *testing.T) {
	registry := newSubmitRegistry()
	var calls atomic.Int32
	handler := registry.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	for _, body := range []string{"", "submit_id=short"} {
		request := httptest.NewRequest(http.MethodPost, "/server/preferences", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("body %q status = %d, want 400", body, response.Code)
		}
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("handler calls = %d, want 0", got)
	}
}

func TestSubmitRegistryConflictsWhenAnIDTargetsAnotherRoute(t *testing.T) {
	registry := newSubmitRegistry()
	var calls atomic.Int32
	makeHandler := func() http.Handler {
		return registry.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			calls.Add(1)
		}))
	}
	for _, path := range []string{"/server/contact", "/server/preferences"} {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader("submit_id="+strings.Repeat("b", 64)))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		makeHandler().ServeHTTP(response, request)
		want := http.StatusOK
		if path == "/server/preferences" {
			want = http.StatusConflict
		}
		if response.Code != want {
			t.Errorf("POST %s status = %d, want %d", path, response.Code, want)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler calls = %d, want 1", got)
	}
}

func TestSubmitRegistryBoundsAndReplaysOversizedResponses(t *testing.T) {
	registry := newSubmitRegistry()
	var calls atomic.Int32
	handler := registry.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write(make([]byte, submitMaxResponseBytes+1))
	}))
	var first *httptest.ResponseRecorder
	for attempt := 0; attempt < 2; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/server/contact", strings.NewReader(url.Values{
			"submit_id": {strings.Repeat("c", 64)},
		}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusServiceUnavailable || response.Body.Len() == 0 {
			t.Fatalf("oversized response status/body = %d/%q", response.Code, response.Body.String())
		}
		if attempt == 0 {
			first = response
		} else if response.Body.String() != first.Body.String() {
			t.Fatalf("replayed oversized response = %q, want %q", response.Body.String(), first.Body.String())
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler calls = %d, want 1", got)
	}
	if registry.storedBytes > submitMaxStoredBytes {
		t.Fatalf("stored response bytes = %d, exceeds limit %d", registry.storedBytes, submitMaxStoredBytes)
	}
}

func TestSubmitRegistryExpiresResultsWithPriorityQueue(t *testing.T) {
	registry := newSubmitRegistry()
	now := time.Now()
	entry, owner, conflict, full := registry.reserve(strings.Repeat("d", 64), "POST /server/contact", now)
	if !owner || conflict || full {
		t.Fatalf("reserve = owner %t, conflict %t, full %t", owner, conflict, full)
	}
	registry.complete(strings.Repeat("d", 64), entry, submitResult{body: []byte("result")}, now)
	if registry.storedBytes != int64(len("result")) {
		t.Fatalf("stored bytes = %d, want %d", registry.storedBytes, len("result"))
	}
	_, owner, conflict, full = registry.reserve(strings.Repeat("e", 64), "POST /server/contact", now.Add(submitIDLifetime))
	if !owner || conflict || full {
		t.Fatalf("reserve after expiry = owner %t, conflict %t, full %t", owner, conflict, full)
	}
	if registry.storedBytes != 0 || len(registry.entries) != 1 {
		t.Fatalf("expired result retained: stored bytes %d, entries %d", registry.storedBytes, len(registry.entries))
	}
}

func TestSubmitRegistryAppliesBookmarkImportLimitBeforeMultipartParsing(t *testing.T) {
	var called atomic.Bool
	middleware := newSubmitRegistry().Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called.Store(true)
	}))
	request := httptest.NewRequest(http.MethodPost, "/manuals/server/preferences/bookmarks/import", strings.NewReader(strings.Repeat("x", handler.MaxBookmarkTransferBytes+1)))
	request.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	response := httptest.NewRecorder()
	middleware.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized bookmark import status = %d, want 413", response.Code)
	}
	if called.Load() {
		t.Fatal("oversized bookmark import reached the route handler")
	}
}
