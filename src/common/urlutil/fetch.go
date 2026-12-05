// Package urlutil contains validated URL helpers shared by server features.
package urlutil

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultImageMaxSize = int64(10 * 1024 * 1024)
	defaultImageTimeout = 30 * time.Second
	maxImageRedirects   = 5
)

var rasterImageTypes = []string{
	"image/png",
	"image/jpeg",
	"image/gif",
	"image/webp",
	"image/x-icon",
}

// FetchRemoteImageConfig configures validated remote image fetching.
type FetchRemoteImageConfig struct {
	MaxSize        int64
	Timeout        time.Duration
	AllowedTypes   []string
	AllowedSchemes []string
}

// DefaultFetchRemoteImageConfig returns the secure production defaults.
func DefaultFetchRemoteImageConfig() FetchRemoteImageConfig {
	return FetchRemoteImageConfig{
		MaxSize:        defaultImageMaxSize,
		Timeout:        defaultImageTimeout,
		AllowedTypes:   append([]string(nil), rasterImageTypes...),
		AllowedSchemes: []string{"https"},
	}
}

type imageResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type imageDialContext func(context.Context, string, string) (net.Conn, error)

// ValidateRemoteURL validates the URL and every resolved address before a fetch.
func ValidateRemoteURL(rawURL string, cfg FetchRemoteImageConfig) error {
	parsed, err := parseRemoteImageURL(rawURL)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultImageTimeout)
	defer cancel()
	_, err = resolvePublicAddresses(ctx, parsed.Hostname(), net.DefaultResolver)
	return err
}

// FetchRemoteImage validates and downloads a bounded raster image over HTTPS.
func FetchRemoteImage(ctx context.Context, rawURL string, cfg FetchRemoteImageConfig) ([]byte, string, error) {
	return fetchRemoteImage(ctx, rawURL, cfg, net.DefaultResolver, (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext, nil)
}

func fetchRemoteImage(ctx context.Context, rawURL string, cfg FetchRemoteImageConfig, resolver imageResolver, dial imageDialContext, tlsConfig *tls.Config) ([]byte, string, error) {
	if ctx == nil {
		return nil, "", fmt.Errorf("image fetch requires a context")
	}
	if resolver == nil || dial == nil {
		return nil, "", fmt.Errorf("image fetch dependencies are unavailable")
	}
	maxSize, timeout, allowed := normalizedImageConfig(cfg)
	parsed, err := parseRemoteImageURL(rawURL)
	if err != nil {
		return nil, "", err
	}
	if _, err := resolvePublicAddresses(ctx, parsed.Hostname(), resolver); err != nil {
		return nil, "", err
	}

	transport := &http.Transport{
		Proxy:                 nil,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		DisableKeepAlives:     true,
		DialContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
			host, port, splitErr := net.SplitHostPort(address)
			if splitErr != nil {
				return nil, fmt.Errorf("invalid image destination: %w", splitErr)
			}
			addresses, resolveErr := resolvePublicAddresses(dialCtx, host, resolver)
			if resolveErr != nil {
				return nil, resolveErr
			}
			var lastErr error
			for _, ip := range addresses {
				conn, dialErr := dial(dialCtx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, fmt.Errorf("connecting to validated image host: %w", lastErr)
		},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) > maxImageRedirects {
				return fmt.Errorf("remote image has too many redirects")
			}
			if _, redirectErr := parseRemoteImageURL(request.URL.String()); redirectErr != nil {
				return fmt.Errorf("remote image redirect rejected: %w", redirectErr)
			}
			if _, redirectErr := resolvePublicAddresses(request.Context(), request.URL.Hostname(), resolver); redirectErr != nil {
				return fmt.Errorf("remote image redirect rejected: %w", redirectErr)
			}
			return nil
		},
	}
	defer transport.CloseIdleConnections()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", fmt.Errorf("creating image request: %w", err)
	}
	request.Header.Set("User-Agent", "casman/1.0")
	request.Header.Set("Accept", strings.Join(allowed, ", "))

	response, err := client.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("fetching remote image: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("unexpected image response status: %d", response.StatusCode)
	}
	contentType, err := mimeType(response.Header.Get("Content-Type"))
	if err != nil || !containsString(allowed, contentType) {
		return nil, "", fmt.Errorf("remote image content type is not allowed: %q", response.Header.Get("Content-Type"))
	}
	if response.ContentLength > maxSize {
		return nil, "", fmt.Errorf("remote image exceeds %d bytes", maxSize)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("reading remote image: %w", err)
	}
	if int64(len(body)) > maxSize {
		return nil, "", fmt.Errorf("remote image exceeds %d bytes", maxSize)
	}
	if detectedImageType(body) != contentType {
		return nil, "", fmt.Errorf("remote image bytes do not match content type %q", contentType)
	}
	return body, contentType, nil
}

func normalizedImageConfig(cfg FetchRemoteImageConfig) (int64, time.Duration, []string) {
	maxSize := cfg.MaxSize
	if maxSize <= 0 || maxSize > defaultImageMaxSize {
		maxSize = defaultImageMaxSize
	}
	timeout := cfg.Timeout
	if timeout <= 0 || timeout > defaultImageTimeout {
		timeout = defaultImageTimeout
	}
	allowed := make([]string, 0, len(rasterImageTypes))
	requested := cfg.AllowedTypes
	if len(requested) == 0 {
		requested = rasterImageTypes
	}
	for _, supported := range rasterImageTypes {
		for _, candidate := range requested {
			if strings.EqualFold(strings.TrimSpace(candidate), supported) {
				allowed = append(allowed, supported)
				break
			}
		}
	}
	if len(allowed) == 0 {
		allowed = append(allowed, rasterImageTypes...)
	}
	return maxSize, timeout, allowed
}

func parseRemoteImageURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid remote image URL: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return nil, fmt.Errorf("remote image URL must use HTTPS")
	}
	if parsed.Opaque != "" || parsed.User != nil || parsed.Fragment != "" || parsed.Hostname() == "" {
		return nil, fmt.Errorf("remote image URL contains disallowed components")
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if looksLikeNonCanonicalIPv4(host) {
		return nil, fmt.Errorf("remote image host uses a non-canonical IP address")
	}
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		!strings.Contains(host, ".") && net.ParseIP(host) == nil {
		return nil, fmt.Errorf("remote image host is local or invalid")
	}
	if parsed.Port() != "" {
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("remote image URL has an invalid port")
		}
	}
	parsed.Host = hostWithPort(host, parsed.Port())
	return parsed, nil
}

func hostWithPort(host, port string) string {
	if port != "" {
		return net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func resolvePublicAddresses(ctx context.Context, host string, resolver imageResolver) ([]net.IP, error) {
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		if isPublicIP(ip) {
			return []net.IP{ip}, nil
		}
		return nil, fmt.Errorf("remote image host resolves to a non-public address")
	}
	results, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolving remote image host: %w", err)
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("remote image host has no addresses")
	}
	addresses := make([]net.IP, 0, len(results))
	for _, result := range results {
		if !isPublicIP(result.IP) {
			return nil, fmt.Errorf("remote image host resolves to a non-public address")
		}
		addresses = append(addresses, result.IP)
	}
	return addresses, nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	address = address.Unmap()
	if address.Is6() && !netip.MustParsePrefix("2000::/3").Contains(address) {
		return false
	}
	blocked := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("2001::/23"),
		netip.MustParsePrefix("2002::/16"),
		netip.MustParsePrefix("3fff::/20"),
	}
	for _, prefix := range blocked {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

func looksLikeNonCanonicalIPv4(host string) bool {
	hasDigit := false
	for _, character := range host {
		if character >= '0' && character <= '9' {
			hasDigit = true
			continue
		}
		if character != '.' {
			return false
		}
	}
	return hasDigit && net.ParseIP(host) == nil
}

func mimeType(header string) (string, error) {
	mediaType, _, err := mime.ParseMediaType(header)
	if err != nil {
		return "", err
	}
	return strings.ToLower(mediaType), nil
}

func detectedImageType(data []byte) string {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	case len(data) >= 4 && data[0] == 0 && data[1] == 0 && data[2] == 1 && data[3] == 0:
		return "image/x-icon"
	default:
		return ""
	}
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
