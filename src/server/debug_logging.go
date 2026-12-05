package server

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	sqlStringLiteral = regexp.MustCompile(`'(?:''|[^'])*'`)
	debugTokenValue  = regexp.MustCompile(`(?i)\b(?:adm|mtr|own)_[a-z0-9_-]{16,}\b`)
)

func (s *Server) debugLogDB(query string, duration time.Duration, rows int64, argumentCount int, err error) {
	if s == nil || s.debugLogger == nil {
		return
	}
	s.debugLogger.Debug("database query",
		"query", sqlStringLiteral.ReplaceAllString(query, "'[redacted]'"),
		"duration_ms", duration.Milliseconds(), "rows", rows,
		"argument_count", argumentCount, "failed", err != nil,
	)
}

func (s *Server) debugLogCache(operation, key string, hit bool, duration time.Duration, failed bool) {
	if s == nil || s.debugLogger == nil {
		return
	}
	digest := sha256.Sum256([]byte(key))
	s.debugLogger.Debug("cache operation", "operation", operation,
		"key_hash", hex.EncodeToString(digest[:8]), "hit", hit,
		"duration_us", duration.Microseconds(), "failed", failed,
	)
}

func (s *Server) debugMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		limit := s.cfg.Server.Debug.MaxBodyLogSizeBytes()
		if !s.cfg.Server.Debug.LogBodies {
			limit = 0
		}
		var requestBody []byte
		requestTruncated := false
		if limit > 0 && r.Body != nil {
			requestBody, requestTruncated = readDebugRequestBody(r, limit)
		}
		wrapped := &debugResponseWriter{ResponseWriter: w, limit: int(limit)}
		next.ServeHTTP(wrapped, r)
		if wrapped.status == 0 {
			wrapped.status = http.StatusOK
		}
		attrs := []any{
			"method", r.Method, "path", debugTokenValue.ReplaceAllString(r.URL.Path, "[redacted]"), "query", redactDebugQuery(r.URL.RawQuery),
			"status", wrapped.status, "duration_ms", time.Since(started).Milliseconds(),
			"size", wrapped.size, "remote_addr", r.RemoteAddr, "user_agent", debugTokenValue.ReplaceAllString(r.UserAgent(), "[redacted]"),
			"referer", redactDebugURL(r.Referer()), "request_id", debugTokenValue.ReplaceAllString(r.Header.Get("X-Request-ID"), "[redacted]"),
			"headers", redactDebugHeaders(r.Header),
		}
		if s.cfg.Server.Debug.LogBodies {
			attrs = append(attrs,
				"request_body", sanitizeDebugBody(r.Header.Get("Content-Type"), requestBody, requestTruncated),
				"response_body", sanitizeDebugBody(wrapped.Header().Get("Content-Type"), wrapped.body.Bytes(), wrapped.truncated),
			)
		}
		s.debugLogger.Debug("request", attrs...)
	})
}

type debugResponseWriter struct {
	http.ResponseWriter
	status    int
	size      int
	limit     int
	truncated bool
	body      bytes.Buffer
}

func (w *debugResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *debugResponseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *debugResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(body)
	w.size += n
	if remaining := w.limit - w.body.Len(); remaining > 0 && n > 0 {
		captured := n
		if captured > remaining {
			captured = remaining
		}
		_, _ = w.body.Write(body[:captured])
	}
	if w.size > w.limit {
		w.truncated = true
	}
	return n, err
}

func (w *debugResponseWriter) Flush() {
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *debugResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

func (w *debugResponseWriter) Push(target string, options *http.PushOptions) error {
	if pusher, ok := w.ResponseWriter.(http.Pusher); ok {
		return pusher.Push(target, options)
	}
	return http.ErrNotSupported
}

func readDebugRequestBody(r *http.Request, limit int64) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	truncated := int64(len(body)) > limit || err != nil
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body))
	if truncated {
		body = body[:limit]
	}
	return body, truncated
}

func sanitizeDebugBody(contentType string, body []byte, truncated bool) string {
	if len(body) == 0 {
		return ""
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	var safe string
	switch mediaType {
	case "application/json", "application/problem+json":
		var value any
		if json.Unmarshal(body, &value) != nil {
			return "[omitted: invalid JSON]"
		}
		encoded, err := json.Marshal(redactDebugJSON(value))
		if err != nil {
			return "[omitted: invalid JSON]"
		}
		safe = string(encoded)
	case "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(body))
		if err != nil {
			return "[omitted: invalid form]"
		}
		for key := range values {
			if isSensitiveDebugName(key) {
				values[key] = []string{"[redacted]"}
			}
		}
		safe = values.Encode()
	default:
		return "[omitted: unsupported content type]"
	}
	safe = debugTokenValue.ReplaceAllString(safe, "[redacted]")
	if truncated {
		safe += " [truncated]"
	}
	return safe
}

func redactDebugQuery(raw string) string {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "[omitted: invalid query]"
	}
	for key := range values {
		if isSensitiveDebugName(key) {
			values[key] = []string{"[redacted]"}
		}
	}
	return debugTokenValue.ReplaceAllString(values.Encode(), "[redacted]")
}

func redactDebugURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return ""
	}
	parsed.RawQuery = redactDebugQuery(parsed.RawQuery)
	parsed.User = nil
	return debugTokenValue.ReplaceAllString(parsed.String(), "[redacted]")
}

func redactDebugHeaders(headers http.Header) map[string][]string {
	result := make(map[string][]string, len(headers))
	for name, values := range headers {
		if isSensitiveDebugName(name) {
			result[name] = []string{"[redacted]"}
			continue
		}
		switch strings.ToLower(name) {
		case "accept", "content-type", "origin", "referer", "user-agent", "x-request-id":
			copied := append([]string(nil), values...)
			for index := range copied {
				copied[index] = debugTokenValue.ReplaceAllString(copied[index], "[redacted]")
			}
			result[name] = copied
		default:
			result[name] = []string{"[omitted]"}
		}
	}
	return result
}

func isSensitiveDebugName(name string) bool {
	lower := strings.ToLower(name)
	for _, part := range []string{"authorization", "cookie", "token", "secret", "password", "credential", "private", "api_key", "apikey", "auth", "session", "code", "key", "bookmark"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

var (
	_ http.Flusher  = (*debugResponseWriter)(nil)
	_ http.Hijacker = (*debugResponseWriter)(nil)
	_ http.Pusher   = (*debugResponseWriter)(nil)
)
