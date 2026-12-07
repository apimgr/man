package ssl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestLookupPublicIPFallsThroughNonSuccessResponses(t *testing.T) {
	var firstCalls atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		firstCalls.Add(1)
		http.Error(w, "unavailable", http.StatusForbidden)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("8.8.8.8\n"))
	}))
	defer second.Close()

	got, err := lookupPublicIP(context.Background(), 4, []string{first.URL, second.URL})
	if err != nil || got != "8.8.8.8" || firstCalls.Load() != 1 {
		t.Fatalf("lookupPublicIP() = %q, %v; first service calls = %d", got, err, firstCalls.Load())
	}
}

func TestLookupPublicIPRejectsNonBareOrWrongFamilyAddresses(t *testing.T) {
	for _, body := range []string{"your IP is 8.8.8.8", "2001:4860:4860::8888"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		got, err := lookupPublicIP(context.Background(), 4, []string{server.URL})
		server.Close()
		if err == nil || got != "" {
			t.Errorf("lookupPublicIP(%q) = %q, %v; want no answer", body, got, err)
		}
	}
}
