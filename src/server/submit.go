package server

import (
	"bytes"
	"container/heap"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/casapps/casman/src/common/i18n"
	"github.com/casapps/casman/src/common/submitid"
	"github.com/casapps/casman/src/server/handler"
	"github.com/casapps/casman/src/server/store"
)

const (
	submitIDLifetime       = submitid.MaxAge
	submitIDLimit          = 65536
	submitMaxResponseBytes = 4 << 20
	submitMaxStoredBytes   = 128 << 20
)

var submitIDPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type submitResult struct {
	header http.Header
	status int
	body   []byte
}

type submitEntry struct {
	target  string
	done    chan struct{}
	result  submitResult
	expires time.Time
	ready   bool
}

type submitExpiry struct {
	id      string
	expires time.Time
}

type submitExpiryHeap []submitExpiry

func (h submitExpiryHeap) Len() int           { return len(h) }
func (h submitExpiryHeap) Less(i, j int) bool { return h[i].expires.Before(h[j].expires) }
func (h submitExpiryHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *submitExpiryHeap) Push(value any)    { *h = append(*h, value.(submitExpiry)) }
func (h *submitExpiryHeap) Pop() any {
	items := *h
	last := items[len(items)-1]
	*h = items[:len(items)-1]
	return last
}

type submitRegistry struct {
	db            *store.DB
	signingKey    []byte
	mu            sync.Mutex
	entries       map[string]*submitEntry
	expiries      submitExpiryHeap
	storedBytes   int64
	reservedBytes int64
}

func newSubmitRegistry() *submitRegistry {
	return &submitRegistry{entries: make(map[string]*submitEntry)}
}

func (s *submitRegistry) configure(db *store.DB, key []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = db
	s.signingKey = append([]byte(nil), key...)
}

func (s *submitRegistry) signingSecret() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.signingKey...)
}

func (s *submitRegistry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost || !isHTMLFormRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		var parseErr error
		if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
			limit := int64(2 << 20)
			if isBookmarkImportRequest(r) {
				limit = int64(handler.MaxBookmarkTransferBytes)
			}
			if r.ContentLength > limit {
				writeSubmitError(w, r, http.StatusRequestEntityTooLarge, "errors.payload_too_large")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			parseErr = r.ParseMultipartForm(32 << 20)
		} else {
			parseErr = r.ParseForm()
		}
		if parseErr == nil && r.MultipartForm != nil {
			defer func() {
				if err := r.MultipartForm.RemoveAll(); err != nil {
					log.Printf("form upload temporary files could not be removed: %v", err)
				}
			}()
		}
		if parseErr != nil {
			status, key := http.StatusBadRequest, "errors.bad_request"
			var maxBytesError *http.MaxBytesError
			if errors.As(parseErr, &maxBytesError) {
				status, key = http.StatusRequestEntityTooLarge, "errors.payload_too_large"
			}
			writeSubmitError(w, r, status, key)
			return
		}
		if isContactStepRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		id := r.PostFormValue("submit_id")
		s.mu.Lock()
		db, key := s.db, append([]byte(nil), s.signingKey...)
		s.mu.Unlock()
		if db != nil {
			s.handlePersistent(w, r, next, db, key, id)
			return
		}
		if !submitIDPattern.MatchString(id) {
			writeSubmitError(w, r, http.StatusBadRequest, "errors.bad_request")
			return
		}

		target := r.Method + " " + r.URL.RequestURI()
		entry, owner, conflict, full := s.reserve(id, target, time.Now())
		if full {
			writeSubmitError(w, r, http.StatusServiceUnavailable, "errors.service_unavailable")
			return
		}
		if conflict {
			writeSubmitError(w, r, http.StatusConflict, "errors.conflict")
			return
		}
		if !owner {
			select {
			case <-entry.done:
				writeSubmitResult(w, entry.result)
			case <-r.Context().Done():
				writeSubmitError(w, r, http.StatusServiceUnavailable, "errors.service_unavailable")
			}
			return
		}

		captured := &submitResponseWriter{header: make(http.Header), maxBytes: submitMaxResponseBytes}
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					log.Printf("form submission panic: %v", recovered)
					captured.header = make(http.Header)
					captured.status = 0
					captured.body.Reset()
					writeRequestError(captured, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal Server Error")
				}
				if captured.overflow {
					captured.header = make(http.Header)
					captured.status = 0
					captured.body.Reset()
					writeSubmitError(captured, r, http.StatusServiceUnavailable, "errors.service_unavailable")
				}
				result := captured.result()
				s.complete(id, entry, result, time.Now())
			}()
			next.ServeHTTP(captured, r)
		}()
		writeSubmitResult(w, entry.result)
	})
}

func isBookmarkImportRequest(r *http.Request) bool {
	return strings.HasSuffix(r.URL.Path, "/server/preferences/bookmarks/import")
}

func isHTMLFormRequest(r *http.Request) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]))
	return mediaType == "application/x-www-form-urlencoded" || mediaType == "multipart/form-data"
}

func (s *submitRegistry) reserve(id, target string, now time.Time) (*submitEntry, bool, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.expiries) > 0 && !now.Before(s.expiries[0].expires) {
		expired := heap.Pop(&s.expiries).(submitExpiry)
		entry, exists := s.entries[expired.id]
		if exists && entry.ready && entry.expires.Equal(expired.expires) {
			delete(s.entries, expired.id)
			s.storedBytes -= int64(len(entry.result.body))
		}
	}
	if entry, exists := s.entries[id]; exists {
		if entry.target != target {
			return nil, false, true, false
		}
		return entry, false, false, false
	}
	if len(s.entries) >= submitIDLimit || s.storedBytes+s.reservedBytes+submitMaxResponseBytes > submitMaxStoredBytes {
		return nil, false, false, true
	}
	entry := &submitEntry{target: target, done: make(chan struct{})}
	s.entries[id] = entry
	s.reservedBytes += submitMaxResponseBytes
	return entry, true, false, false
}

func (s *submitRegistry) complete(id string, entry *submitEntry, result submitResult, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry.result = result
	entry.expires = now.Add(submitIDLifetime)
	entry.ready = true
	s.reservedBytes -= submitMaxResponseBytes
	s.storedBytes += int64(len(result.body))
	heap.Push(&s.expiries, submitExpiry{id: id, expires: entry.expires})
	close(entry.done)
	if s.entries[id] != entry {
		delete(s.entries, id)
	}
}

type submitResponseWriter struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	maxBytes int
	overflow bool
}

func (w *submitResponseWriter) Header() http.Header { return w.header }

func (w *submitResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *submitResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.body.Len()+len(body) > w.maxBytes {
		w.overflow = true
		return 0, http.ErrContentLength
	}
	return w.body.Write(body)
}

func (w *submitResponseWriter) result() submitResult {
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	return submitResult{header: w.header.Clone(), status: status, body: append([]byte(nil), w.body.Bytes()...)}
}

func writeSubmitResult(w http.ResponseWriter, result submitResult) {
	for name, values := range result.header {
		w.Header()[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
	}
	w.WriteHeader(result.status)
	_, _ = w.Write(result.body)
}

func writeSubmitError(w http.ResponseWriter, r *http.Request, status int, key string) {
	message := i18n.Translate(i18n.LangFromRequest(r), key)
	http.Error(w, message, status)
}

func isContactStepRequest(r *http.Request) bool {
	if r.URL.Path != "/server/contact" {
		return false
	}
	step := r.PostFormValue("step")
	return step == "submit" || step == "edit"
}

func (s *submitRegistry) handlePersistent(w http.ResponseWriter, r *http.Request, next http.Handler, db *store.DB, key []byte, id string) {
	now := time.Now().UTC()
	if _, valid := submitid.Verify(key, id, now); !valid {
		location := "/"
		if ref := r.Referer(); ref != "" {
			if parsed, parseErr := url.Parse(ref); parseErr == nil && parsed.Host == "" && strings.HasPrefix(parsed.Path, "/") {
				location = parsed.RequestURI()
			}
		}
		separator := "?"
		if strings.Contains(location, "?") {
			separator = "&"
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, location+separator+"form_expired=1", http.StatusSeeOther)
		return
	}
	token := GetCSRFToken(r)
	if token == "" {
		writeSubmitError(w, r, http.StatusBadRequest, "errors.bad_request")
		return
	}
	hash := sha256.Sum256([]byte(token))
	session := fmt.Sprintf("%x", hash[:])
	target := r.Method + " " + r.URL.RequestURI()
	record, owner, err := db.ReserveFormSubmission(r.Context(), session, id, target, now)
	if err != nil {
		writeSubmitError(w, r, http.StatusServiceUnavailable, "errors.service_unavailable")
		return
	}
	if record.Target != target {
		writeSubmitError(w, r, http.StatusConflict, "errors.conflict")
		return
	}
	if !owner {
		deadline := time.NewTimer(10 * time.Second)
		ticker := time.NewTicker(50 * time.Millisecond)
		defer deadline.Stop()
		defer ticker.Stop()
		for record.State == "in_flight" {
			select {
			case <-r.Context().Done():
				writeSubmitError(w, r, http.StatusConflict, "errors.submit_still_processing")
				return
			case <-deadline.C:
				writeSubmitError(w, r, http.StatusConflict, "errors.submit_still_processing")
				return
			case <-ticker.C:
				var readErr error
				record, readErr = db.GetFormSubmission(r.Context(), session, id)
				if readErr != nil {
					writeSubmitError(w, r, http.StatusServiceUnavailable, "errors.service_unavailable")
					return
				}
			}
		}
		writeStoredSubmission(w, record)
		return
	}
	captured := &submitResponseWriter{header: make(http.Header), maxBytes: submitMaxResponseBytes}
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("form submission panic: %v", recovered)
				captured.header, captured.status = make(http.Header), 0
				captured.body.Reset()
				writeRequestError(captured, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal Server Error")
			}
			if captured.overflow {
				captured.header, captured.status = make(http.Header), 0
				captured.body.Reset()
				writeSubmitError(captured, r, http.StatusServiceUnavailable, "errors.service_unavailable")
			}
			result := captured.result()
			if result.status >= http.StatusBadRequest {
				if replacement, issueErr := submitid.Issue(key, time.Now().UTC()); issueErr == nil {
					result.header.Set("X-Submit-ID", replacement)
					captured.header.Set("X-Submit-ID", replacement)
				}
			}
			headers, _ := json.Marshal(result.header)
			if err := db.CompleteFormSubmission(context.Background(), session, id, result.status, string(headers), result.body, time.Now().UTC()); err != nil {
				log.Printf("form submission result could not be saved: %v", err)
			}
		}()
		next.ServeHTTP(captured, r)
	}()
	writeSubmitResult(w, captured.result())
}

func writeStoredSubmission(w http.ResponseWriter, record store.FormSubmission) {
	var headers http.Header
	if err := json.Unmarshal([]byte(record.Headers), &headers); err != nil {
		headers = make(http.Header)
	}
	writeSubmitResult(w, submitResult{header: headers, status: record.Status, body: record.Body})
}
