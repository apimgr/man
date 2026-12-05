package urlutil

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

type staticResolver struct {
	mu      sync.Mutex
	results map[string][]net.IPAddr
}

type sequenceResolver struct {
	mu      sync.Mutex
	results [][]net.IPAddr
	calls   int
}

func (r *sequenceResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	index := r.calls
	r.calls++
	if index >= len(r.results) {
		index = len(r.results) - 1
	}
	return append([]net.IPAddr(nil), r.results[index]...), nil
}

func (r *staticResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]net.IPAddr(nil), r.results[host]...), nil
}

func newImageTestServer(t *testing.T, handler http.Handler) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "images.example"},
		DNSNames: []string{"images.example"}, NotBefore: now.Add(-time.Minute),
		NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	)
	if err != nil {
		t.Fatal(err)
	}
	cert.Leaf = certificate
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	return server, roots
}

func testFetcher(server *httptest.Server, roots *x509.CertPool) (imageResolver, imageDialContext, *tls.Config) {
	host, portText, _ := net.SplitHostPort(server.Listener.Addr().String())
	port, _ := strconv.Atoi(portText)
	resolver := &staticResolver{results: map[string][]net.IPAddr{
		"images.example":   {{IP: net.ParseIP("93.184.216.34")}},
		"redirect.example": {{IP: net.ParseIP("93.184.216.35")}},
	}}
	dialer := &net.Dialer{Timeout: time.Second}
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, net.JoinHostPort(host, strconv.Itoa(port)))
	}
	return resolver, dial, &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
}

func TestFetchRemoteImageReturnsVerifiedRasterImage(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	png := []byte("\x89PNG\r\n\x1a\nimage")
	server, roots := newImageTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png; charset=binary")
		_, _ = w.Write(png)
	}))
	resolver, dial, tlsConfig := testFetcher(server, roots)
	body, contentType, err := fetchRemoteImage(context.Background(), "https://images.example/logo.png", DefaultFetchRemoteImageConfig(), resolver, dial, tlsConfig)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "image/png" || string(body) != string(png) {
		t.Fatalf("fetched type/body = %q/%q", contentType, body)
	}
}

func TestFetchRemoteImageRejectsDNSRebindingBeforeDial(t *testing.T) {
	resolver := &sequenceResolver{results: [][]net.IPAddr{
		{{IP: net.ParseIP("93.184.216.34")}},
		{{IP: net.ParseIP("10.0.0.8")}},
	}}
	dialCalls := 0
	dial := func(context.Context, string, string) (net.Conn, error) {
		dialCalls++
		return nil, nil
	}
	_, _, err := fetchRemoteImage(context.Background(), "https://images.example/image", DefaultFetchRemoteImageConfig(), resolver, dial, nil)
	if err == nil || dialCalls != 0 {
		t.Fatalf("DNS rebinding result err=%v dial calls=%d, want reject before dialing", err, dialCalls)
	}
}

func TestValidateRemoteImageRejectsUnsafeURLsAndAddresses(t *testing.T) {
	resolver := &staticResolver{results: map[string][]net.IPAddr{
		"public.example":  {{IP: net.ParseIP("93.184.216.34")}},
		"private.example": {{IP: net.ParseIP("10.0.0.8")}},
		"mixed.example":   {{IP: net.ParseIP("93.184.216.34")}, {IP: net.ParseIP("127.0.0.1")}},
	}}
	for _, raw := range []string{
		"http://public.example/image.png",
		"https://user:pass@public.example/image.png", // trufflehog:ignore
		"https://public.example/image.png#fragment",
		"https://localhost/image.png",
		"https://service.local/image.png",
		"https://service.internal/image.png",
		"https://private.example/image.png",
		"https://mixed.example/image.png",
		"https://127.0.0.1/image.png",
		"https://[::1]/image.png",
	} {
		parsed, err := parseRemoteImageURL(raw)
		if err == nil {
			_, err = resolvePublicAddresses(context.Background(), parsed.Hostname(), resolver)
		}
		if err == nil {
			t.Errorf("unsafe remote image URL %q was accepted", raw)
		}
	}
}

func TestFetchRemoteImageRejectsPrivateRedirectAndRedirectLoop(t *testing.T) {
	tests := []struct {
		name   string
		handle func(http.ResponseWriter, *http.Request)
	}{
		{
			name: "private redirect",
			handle: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "https://127.0.0.1/private.png", http.StatusFound)
			},
		},
		{
			name: "redirect limit",
			handle: func(w http.ResponseWriter, r *http.Request) {
				count, _ := strconv.Atoi(r.URL.Query().Get("n"))
				http.Redirect(w, r, "/loop?n="+strconv.Itoa(count+1), http.StatusFound)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server, roots := newImageTestServer(t, http.HandlerFunc(test.handle))
			resolver, dial, tlsConfig := testFetcher(server, roots)
			_, _, err := fetchRemoteImage(context.Background(), "https://images.example/loop?n=0", DefaultFetchRemoteImageConfig(), resolver, dial, tlsConfig)
			if err == nil {
				t.Fatal("unsafe or excessive redirect was accepted")
			}
		})
	}
}

func TestFetchRemoteImageRejectsTypeMismatchAndOversize(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        []byte
		maxSize     int64
	}{
		{name: "non-image", contentType: "text/html", body: []byte("<html>")},
		{name: "mismatched bytes", contentType: "image/png", body: []byte("<html>")},
		{name: "oversize", contentType: "image/png", body: []byte("\x89PNG\r\n\x1a\nlarge"), maxSize: 8},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server, roots := newImageTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", test.contentType)
				_, _ = w.Write(test.body)
			}))
			resolver, dial, tlsConfig := testFetcher(server, roots)
			cfg := DefaultFetchRemoteImageConfig()
			if test.maxSize > 0 {
				cfg.MaxSize = test.maxSize
			}
			if _, _, err := fetchRemoteImage(context.Background(), "https://images.example/image", cfg, resolver, dial, tlsConfig); err == nil {
				t.Fatal("invalid remote image was accepted")
			}
		})
	}
}
