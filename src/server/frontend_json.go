package server

import (
	"bytes"
	"net/http"
	"strings"
)

type frontendJSONResponseWriter struct {
	underlying http.ResponseWriter
	request    *http.Request
	status     int
	body       bytes.Buffer
	committed  bool
}

func (w *frontendJSONResponseWriter) Header() http.Header {
	return w.underlying.Header()
}

func (w *frontendJSONResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *frontendJSONResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.committed {
		return w.underlying.Write(body)
	}
	return w.body.Write(body)
}

func (w *frontendJSONResponseWriter) Flush() {
	w.commit()
	if flusher, ok := w.underlying.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *frontendJSONResponseWriter) Unwrap() http.ResponseWriter {
	return w.underlying
}

func (w *frontendJSONResponseWriter) commit() {
	if w.committed {
		return
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.committed = true
	w.underlying.WriteHeader(w.status)
	if w.body.Len() > 0 {
		_, _ = w.underlying.Write(w.body.Bytes())
		w.body.Reset()
	}
}

func (w *frontendJSONResponseWriter) finish() {
	if w.committed {
		return
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if !strings.Contains(strings.ToLower(w.Header().Get("Content-Type")), "text/html") {
		w.commit()
		return
	}
	writeFrontendJSONNotAcceptable(w.underlying, w.request, w.request.Method)
	w.committed = true
}
