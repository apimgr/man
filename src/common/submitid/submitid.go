package submitid

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

const MaxAge = 24 * time.Hour

var domain = []byte("casman-submit-v1\x00")

func Issue(key []byte, now time.Time) (string, error) {
	if len(key) != 32 {
		return "", errors.New("submit-ID signing key must be 32 bytes")
	}
	payload := make([]byte, 40)
	binary.BigEndian.PutUint64(payload[:8], uint64(now.UTC().Unix()))
	if _, err := rand.Read(payload[8:]); err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(domain)
	_, _ = mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func Verify(key []byte, value string, now time.Time) (time.Time, bool) {
	if len(key) != 32 {
		return time.Time{}, false
	}
	encoded, signature, ok := strings.Cut(value, ".")
	if !ok || strings.Contains(signature, ".") {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(payload) != 40 || base64.RawURLEncoding.EncodeToString(payload) != encoded {
		return time.Time{}, false
	}
	provided, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size || base64.RawURLEncoding.EncodeToString(provided) != signature {
		return time.Time{}, false
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(domain)
	_, _ = mac.Write(payload)
	if !hmac.Equal(mac.Sum(nil), provided) {
		return time.Time{}, false
	}
	issued := time.Unix(int64(binary.BigEndian.Uint64(payload[:8])), 0).UTC()
	if issued.After(now.UTC()) || now.UTC().Sub(issued) > MaxAge {
		return time.Time{}, false
	}
	return issued, true
}
